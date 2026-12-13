//go:build linux

package capture

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	"clicker-lan/internal/keymap"
	"clicker-lan/internal/protocol"
)

const (
	evSyn = 0x00
	evKey = 0x01
	evRel = 0x02

	relHWheel = 0x06
	relWheel  = 0x08

	eviocgID       = 0x80084502
	eviocgName256  = 0x81004506
	eviocgBit0_8   = 0x80084520
	eviocGrab      = 0x40044590
	virtualDevName = "clicker-lan-virtual"
)

type linuxInputID struct {
	Bustype uint16
	Vendor  uint16
	Product uint16
	Version uint16
}

type linuxInputEvent struct {
	Time  syscall.Timeval
	Type  uint16
	Code  uint16
	Value int32
}

// ListDevices enumerates Linux /dev/input/event* devices that emit key or relative events.
func ListDevices() ([]DeviceInfo, error) {
	paths, err := eventDevicePaths()
	if err != nil {
		return nil, err
	}
	var out []DeviceInfo
	for _, p := range paths {
		info, ok, _ := probeDevice(p)
		if ok {
			out = append(out, info)
		}
	}
	return out, nil
}

// Capture monitors matching Linux evdev devices and emits InputEvents until ctx is canceled.
func Capture(ctx context.Context, opts Options, emit func(protocol.InputEvent)) error {
	epfd, err := syscall.EpollCreate1(syscall.EPOLL_CLOEXEC)
	if err != nil {
		return fmt.Errorf("epoll_create1: %w", err)
	}
	defer syscall.Close(epfd)

	type openDev struct {
		fd   int
		info DeviceInfo
		grab bool
	}

	openedByPath := make(map[string]*openDev)
	openedByFD := make(map[int]*openDev)

	closeDev := func(d *openDev) {
		_ = syscall.EpollCtl(epfd, syscall.EPOLL_CTL_DEL, d.fd, nil)
		if d.grab {
			_, _, _ = syscall.Syscall(syscall.SYS_IOCTL, uintptr(d.fd), eviocGrab, 0)
		}
		_ = syscall.Close(d.fd)
		delete(openedByPath, d.info.ID)
		delete(openedByFD, d.fd)
	}

	defer func() {
		for _, d := range openedByPath {
			closeDev(d)
		}
	}()

	var warnedWait bool
	var permErrSeen bool

	scanDevices := func() error {
		paths, err := eventDevicePaths()
		if err != nil {
			return err
		}
		permDenied := false
		for _, p := range paths {
			if _, already := openedByPath[p]; already {
				continue
			}
			info, ok, probeErr := probeDevice(p)
			if probeErr != nil && errors.Is(probeErr, os.ErrPermission) {
				permDenied = true
			}
			if !ok {
				continue
			}
			if info.Name == virtualDevName {
				continue
			}
			if !MatchesDeviceFilter(info, opts.DeviceFilter) {
				continue
			}

			fd, err := syscall.Open(p, syscall.O_RDONLY|syscall.O_NONBLOCK|syscall.O_CLOEXEC, 0)
			if err != nil {
				if errors.Is(err, syscall.EACCES) || errors.Is(err, syscall.EPERM) {
					permDenied = true
				}
				continue
			}

			grabbed := false
			if opts.Grab {
				if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, uintptr(fd), eviocGrab, 1); errno != 0 {
					if opts.Logger != nil {
						opts.Logger.Printf("warning: EVIOCGRAB failed on %s (%s): %v", p, info.Name, errno)
					}
				} else {
					grabbed = true
				}
			}

			ev := syscall.EpollEvent{
				Events: syscall.EPOLLIN,
				Fd:     int32(fd),
			}
			if err := syscall.EpollCtl(epfd, syscall.EPOLL_CTL_ADD, fd, &ev); err != nil {
				if grabbed {
					_, _, _ = syscall.Syscall(syscall.SYS_IOCTL, uintptr(fd), eviocGrab, 0)
				}
				_ = syscall.Close(fd)
				continue
			}

			d := &openDev{fd: fd, info: info, grab: grabbed}
			openedByPath[p] = d
			openedByFD[fd] = d
			if opts.Logger != nil {
				opts.Logger.Printf("listening on %s (%s [%s], type=%s, grab=%v)",
					info.ID, info.Name, info.VIDPID(), info.Type, grabbed)
			}
			warnedWait = false
		}

		if len(openedByPath) == 0 {
			if permDenied && !permErrSeen {
				permErrSeen = true
				if opts.DeviceFilter == "" {
					return fmt.Errorf("permission denied reading /dev/input/event*; run with sudo or add your user to the 'input' group")
				}
				if opts.Logger != nil {
					opts.Logger.Printf("permission denied on some /dev/input/event* devices; run with sudo or add user to 'input' group")
				}
			}
			if !warnedWait && opts.Logger != nil {
				warnedWait = true
				if opts.DeviceFilter != "" {
					opts.Logger.Printf("waiting for input device matching %q...", opts.DeviceFilter)
				} else {
					opts.Logger.Printf("waiting for input devices...")
				}
			}
		}
		return nil
	}

	if err := scanDevices(); err != nil {
		return err
	}

	var seq atomic.Uint64
	evSize := int(unsafe.Sizeof(linuxInputEvent{}))
	readBuf := make([]byte, evSize*64)
	epEvents := make([]syscall.EpollEvent, 16)
	lastScan := time.Now()

	for {
		if ctx.Err() != nil {
			return nil
		}

		if time.Since(lastScan) >= 1500*time.Millisecond {
			if err := scanDevices(); err != nil {
				return err
			}
			lastScan = time.Now()
		}

		n, err := syscall.EpollWait(epfd, epEvents, 250)
		if err != nil {
			if errors.Is(err, syscall.EINTR) {
				continue
			}
			return fmt.Errorf("epoll_wait: %w", err)
		}

		for i := 0; i < n; i++ {
			fd := int(epEvents[i].Fd)
			d, ok := openedByFD[fd]
			if !ok {
				continue
			}
			if epEvents[i].Events&(syscall.EPOLLERR|syscall.EPOLLHUP) != 0 && epEvents[i].Events&syscall.EPOLLIN == 0 {
				if opts.Logger != nil {
					opts.Logger.Printf("device disconnected: %s (%s)", d.info.ID, d.info.Name)
				}
				closeDev(d)
				continue
			}

			for {
				nr, rerr := syscall.Read(fd, readBuf)
				if nr > 0 {
					count := nr / evSize
					for j := 0; j < count; j++ {
						off := j * evSize
						var ie linuxInputEvent
						copy(unsafe.Slice((*byte)(unsafe.Pointer(&ie)), evSize), readBuf[off:off+evSize])
						if ev, ok := translateLinuxEvent(ie, d.info.Name, opts, &seq); ok {
							emit(ev)
						}
					}
				}
				if rerr != nil {
					if errors.Is(rerr, syscall.EAGAIN) || errors.Is(rerr, syscall.EWOULDBLOCK) {
						break
					}
					if errors.Is(rerr, syscall.EINTR) {
						continue
					}
					if opts.Logger != nil {
						opts.Logger.Printf("device disconnected: %s (%s): %v", d.info.ID, d.info.Name, rerr)
					}
					closeDev(d)
					break
				}
				if nr == 0 {
					break
				}
			}
		}
	}
}

func translateLinuxEvent(ie linuxInputEvent, devName string, opts Options, seq *atomic.Uint64) (protocol.InputEvent, bool) {
	switch ie.Type {
	case evKey:
		var action protocol.KeyAction
		switch ie.Value {
		case 1:
			action = protocol.ActionDown
		case 0:
			action = protocol.ActionUp
		case 2:
			if !opts.IncludeRepeat {
				return protocol.InputEvent{}, false
			}
			action = protocol.ActionDown
		default:
			return protocol.InputEvent{}, false
		}
		k, ok := keymap.FromLinuxCode(ie.Code)
		if !ok || !opts.ShouldEmitKey(k) {
			return protocol.InputEvent{}, false
		}
		return protocol.InputEvent{
			Kind:   protocol.EventKey,
			Key:    k,
			Action: action,
			Seq:    seq.Add(1),
			Device: devName,
		}, true

	case evRel:
		if !opts.IncludeScroll {
			return protocol.InputEvent{}, false
		}
		if ie.Code == relWheel && ie.Value != 0 {
			return protocol.InputEvent{
				Kind:   protocol.EventScroll,
				DeltaY: ie.Value,
				Seq:    seq.Add(1),
				Device: devName,
			}, true
		}
		if ie.Code == relHWheel && ie.Value != 0 {
			return protocol.InputEvent{
				Kind:   protocol.EventScroll,
				DeltaX: ie.Value,
				Seq:    seq.Add(1),
				Device: devName,
			}, true
		}
	case evSyn:
		return protocol.InputEvent{}, false
	}
	return protocol.InputEvent{}, false
}

func eventDevicePaths() ([]string, error) {
	matches, err := filepath.Glob("/dev/input/event*")
	if err != nil {
		return nil, err
	}
	sort.Slice(matches, func(i, j int) bool {
		ni := parseEventNum(matches[i])
		nj := parseEventNum(matches[j])
		if ni != nj {
			return ni < nj
		}
		return matches[i] < matches[j]
	})
	return matches, nil
}

func parseEventNum(p string) int {
	base := filepath.Base(p)
	numStr := strings.TrimPrefix(base, "event")
	n, err := strconv.Atoi(numStr)
	if err != nil {
		return 1 << 30
	}
	return n
}

func probeDevice(devPath string) (DeviceInfo, bool, error) {
	info := DeviceInfo{ID: devPath, Type: "input"}

	fd, err := syscall.Open(devPath, syscall.O_RDONLY|syscall.O_NONBLOCK|syscall.O_CLOEXEC, 0)
	if err == nil {
		defer syscall.Close(fd)

		var nameBuf [256]byte
		if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, uintptr(fd), eviocgName256, uintptr(unsafe.Pointer(&nameBuf[0]))); errno == 0 {
			if idx := bytes.IndexByte(nameBuf[:], 0); idx >= 0 {
				info.Name = string(nameBuf[:idx])
			} else {
				info.Name = string(nameBuf[:])
			}
		}

		var id linuxInputID
		if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, uintptr(fd), eviocgID, uintptr(unsafe.Pointer(&id))); errno == 0 {
			info.VendorID = id.Vendor
			info.ProductID = id.Product
		}

		var evBits [8]byte
		if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, uintptr(fd), eviocgBit0_8, uintptr(unsafe.Pointer(&evBits[0]))); errno == 0 {
			hasKey := evBits[0]&(1<<evKey) != 0
			hasRel := evBits[0]&(1<<evRel) != 0
			if !hasKey && !hasRel {
				return info, false, nil
			}
			switch {
			case hasKey && hasRel:
				info.Type = "keyboard+mouse"
			case hasKey:
				info.Type = "keyboard/key"
			case hasRel:
				info.Type = "mouse"
			}
		}
		return info, true, nil
	}

	// Fallback to sysfs metadata so --list-devices remains informative without root.
	base := filepath.Base(devPath)
	sysDir := filepath.Join("/sys/class/input", base, "device")
	if b, rerr := os.ReadFile(filepath.Join(sysDir, "name")); rerr == nil {
		info.Name = strings.TrimSpace(string(b))
	}
	if b, rerr := os.ReadFile(filepath.Join(sysDir, "id", "vendor")); rerr == nil {
		if v, perr := strconv.ParseUint(strings.TrimSpace(string(b)), 16, 16); perr == nil {
			info.VendorID = uint16(v)
		}
	}
	if b, rerr := os.ReadFile(filepath.Join(sysDir, "id", "product")); rerr == nil {
		if v, perr := strconv.ParseUint(strings.TrimSpace(string(b)), 16, 16); perr == nil {
			info.ProductID = uint16(v)
		}
	}
	if info.Name != "" {
		return info, true, err
	}
	return info, false, err
}
