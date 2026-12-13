//go:build linux

package inject

import (
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"sync"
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

	synReport = 0x00
	relHWheel = 0x06
	relWheel  = 0x08

	busUSB = 0x03

	uiDevCreate  = 0x5501
	uiDevDestroy = 0x5502
	uiDevSetup   = 0x405c5503
	uiSetEvBit   = 0x40045564
	uiSetKeyBit  = 0x40045565
	uiSetRelBit  = 0x40045566
)

type linuxInputID struct {
	Bustype uint16
	Vendor  uint16
	Product uint16
	Version uint16
}

type linuxUinputSetup struct {
	ID           linuxInputID
	Name         [80]byte
	FFEffectsMax uint32
}

type linuxUinputUserDev struct {
	Name         [80]byte
	ID           linuxInputID
	FFEffectsMax uint32
	Absmax       [64]int32
	Absmin       [64]int32
	Absfuzz      [64]int32
	Absflat      [64]int32
}

type linuxInputEvent struct {
	Time  syscall.Timeval
	Type  uint16
	Code  uint16
	Value int32
}

type linuxUinputInjector struct {
	mu sync.Mutex
	f  *os.File
}

// NewSystem creates a Linux /dev/uinput virtual keyboard/mouse injector.
func NewSystem() (Injector, error) {
	var f *os.File
	var openErr error
	for _, devPath := range []string{"/dev/uinput", "/dev/input/uinput"} {
		f, openErr = os.OpenFile(devPath, os.O_WRONLY|syscall.O_NONBLOCK, 0)
		if openErr == nil {
			break
		}
	}
	if openErr != nil {
		return nil, fmt.Errorf("open /dev/uinput: %w (hint: run with sudo or grant udev access to /dev/uinput)", openErr)
	}

	fd := f.Fd()
	cleanup := func() {
		_ = f.Close()
	}

	for _, ev := range []uintptr{evSyn, evKey, evRel} {
		if err := ioctl(fd, uiSetEvBit, ev); err != nil {
			cleanup()
			return nil, fmt.Errorf("uinput UI_SET_EVBIT(%d): %w", ev, err)
		}
	}
	for _, rel := range []uintptr{relWheel, relHWheel} {
		if err := ioctl(fd, uiSetRelBit, rel); err != nil {
			cleanup()
			return nil, fmt.Errorf("uinput UI_SET_RELBIT(%d): %w", rel, err)
		}
	}
	for _, code := range keymap.AllLinuxCodes() {
		if err := ioctl(fd, uiSetKeyBit, uintptr(code)); err != nil {
			cleanup()
			return nil, fmt.Errorf("uinput UI_SET_KEYBIT(%d): %w", code, err)
		}
	}

	setup := linuxUinputSetup{
		ID: linuxInputID{
			Bustype: busUSB,
			Vendor:  0x1209,
			Product: 0x4172,
			Version: 1,
		},
	}
	copy(setup.Name[:], "clicker-lan-virtual")

	err := ioctl(fd, uiDevSetup, uintptr(unsafe.Pointer(&setup)))
	if errors.Is(err, syscall.EINVAL) {
		// Fallback for older Linux kernels without UI_DEV_SETUP.
		var udev linuxUinputUserDev
		copy(udev.Name[:], "clicker-lan-virtual")
		udev.ID = setup.ID
		buf := make([]byte, unsafe.Sizeof(udev))
		copy(buf, unsafe.Slice((*byte)(unsafe.Pointer(&udev)), len(buf)))
		if _, werr := f.Write(buf); werr != nil {
			cleanup()
			return nil, fmt.Errorf("uinput write uinput_user_dev: %w", werr)
		}
	} else if err != nil {
		cleanup()
		return nil, fmt.Errorf("uinput UI_DEV_SETUP: %w", err)
	}

	if err := ioctl(fd, uiDevCreate, 0); err != nil {
		cleanup()
		return nil, fmt.Errorf("uinput UI_DEV_CREATE: %w", err)
	}

	// Give udev / compositor a brief moment to register the new virtual device.
	time.Sleep(150 * time.Millisecond)

	return &linuxUinputInjector{f: f}, nil
}

func (l *linuxUinputInjector) Inject(ev protocol.InputEvent) error {
	l.mu.Lock()
	defer l.mu.Unlock()

	switch ev.Kind {
	case protocol.EventKey:
		code, ok := keymap.ToLinuxCode(ev.Key)
		if !ok {
			return fmt.Errorf("unmapped key %q", ev.Key)
		}
		switch ev.Action {
		case protocol.ActionDown:
			return l.emitKey(code, 1)
		case protocol.ActionUp:
			return l.emitKey(code, 0)
		case protocol.ActionTap:
			if err := l.emitKey(code, 1); err != nil {
				return err
			}
			return l.emitKey(code, 0)
		default:
			return unsupportedEventErr(ev)
		}
	case protocol.EventScroll:
		if ev.DeltaY != 0 {
			if err := l.emit(evRel, relWheel, ev.DeltaY); err != nil {
				return err
			}
		}
		if ev.DeltaX != 0 {
			if err := l.emit(evRel, relHWheel, ev.DeltaX); err != nil {
				return err
			}
		}
		return l.emit(evSyn, synReport, 0)
	default:
		return unsupportedEventErr(ev)
	}
}

func (l *linuxUinputInjector) emitKey(code uint16, value int32) error {
	if err := l.emit(evKey, code, value); err != nil {
		return err
	}
	return l.emit(evSyn, synReport, 0)
}

func (l *linuxUinputInjector) emit(typ, code uint16, value int32) error {
	var tv syscall.Timeval
	_ = syscall.Gettimeofday(&tv)
	evt := linuxInputEvent{
		Time:  tv,
		Type:  typ,
		Code:  code,
		Value: value,
	}
	buf := make([]byte, unsafe.Sizeof(evt))
	copy(buf, unsafe.Slice((*byte)(unsafe.Pointer(&evt)), len(buf)))
	_ = binary.LittleEndian // layout matches native ABI struct linuxInputEvent
	_, err := l.f.Write(buf)
	return err
}

func (l *linuxUinputInjector) Close() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.f == nil {
		return nil
	}
	_ = ioctl(l.f.Fd(), uiDevDestroy, 0)
	err := l.f.Close()
	l.f = nil
	return err
}

func ioctl(fd, req, arg uintptr) error {
	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, fd, req, arg)
	if errno != 0 {
		return errno
	}
	return nil
}
