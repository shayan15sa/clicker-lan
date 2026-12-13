//go:build windows

package capture

import (
	"context"
	"fmt"
	"os"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"unsafe"

	"clicker-lan/internal/keymap"
	"clicker-lan/internal/protocol"
)

const (
	rimTypeMouse    = 0
	rimTypeKeyboard = 1

	ridInput       = 0x10000003
	ridiDeviceName = 0x20000007

	ridevInputSink = 0x00000100

	wmDestroy = 0x0002
	wmClose   = 0x0010
	wmInput   = 0x00FF

	riKeyBreak = 0x0001

	riMouseLeftButtonDown   = 0x0001
	riMouseLeftButtonUp     = 0x0002
	riMouseRightButtonDown  = 0x0004
	riMouseRightButtonUp    = 0x0008
	riMouseMiddleButtonDown = 0x0010
	riMouseMiddleButtonUp   = 0x0020
	riMouseButton4Down      = 0x0040
	riMouseButton4Up        = 0x0080
	riMouseButton5Down      = 0x0100
	riMouseButton5Up        = 0x0200
	riMouseWheel            = 0x0400
	riMouseHWheel           = 0x0800

	hwndMessage = ^uintptr(2) // (HWND)-3

	fileShareRead  = 0x00000001
	fileShareWrite = 0x00000002
	openExisting   = 3
	invalidHandle  = ^uintptr(0)
)

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	hidDLL   = syscall.NewLazyDLL("hid.dll")

	procGetRawInputDeviceList  = user32.NewProc("GetRawInputDeviceList")
	procGetRawInputDeviceInfoW = user32.NewProc("GetRawInputDeviceInfoW")
	procRegisterRawInputDevs   = user32.NewProc("RegisterRawInputDevices")
	procGetRawInputData        = user32.NewProc("GetRawInputData")
	procRegisterClassExW       = user32.NewProc("RegisterClassExW")
	procUnregisterClassW       = user32.NewProc("UnregisterClassW")
	procCreateWindowExW        = user32.NewProc("CreateWindowExW")
	procDestroyWindow          = user32.NewProc("DestroyWindow")
	procDefWindowProcW         = user32.NewProc("DefWindowProcW")
	procGetMessageW            = user32.NewProc("GetMessageW")
	procTranslateMessage       = user32.NewProc("TranslateMessage")
	procDispatchMessageW       = user32.NewProc("DispatchMessageW")
	procPostMessageW           = user32.NewProc("PostMessageW")
	procPostQuitMessage        = user32.NewProc("PostQuitMessage")

	procGetModuleHandleW    = kernel32.NewProc("GetModuleHandleW")
	procCreateFileW         = kernel32.NewProc("CreateFileW")
	procCloseHandle         = kernel32.NewProc("CloseHandle")
	procHidGetProductString = hidDLL.NewProc("HidD_GetProductString")
)

type rawInputDeviceList struct {
	hDevice uintptr
	dwType  uint32
}

type rawInputDevice struct {
	usUsagePage uint16
	usUsage     uint16
	dwFlags     uint32
	hwndTarget  uintptr
}

type rawInputHeader struct {
	dwType  uint32
	dwSize  uint32
	hDevice uintptr
	wParam  uintptr
}

type rawKeyboard struct {
	MakeCode         uint16
	Flags            uint16
	Reserved         uint16
	VKey             uint16
	Message          uint32
	ExtraInformation uint32
}

type rawMouse struct {
	usFlags            uint16
	_pad               uint16
	usButtonFlags      uint16
	usButtonData       uint16
	ulRawButtons       uint32
	lLastX             int32
	lLastY             int32
	ulExtraInformation uint32
}

type wndClassExW struct {
	cbSize        uint32
	style         uint32
	lpfnWndProc   uintptr
	cbClsExtra    int32
	cbWndExtra    int32
	hInstance     uintptr
	hIcon         uintptr
	hCursor       uintptr
	hbrBackground uintptr
	lpszMenuName  *uint16
	lpszClassName *uint16
	hIconSm       uintptr
}

type winPoint struct {
	x int32
	y int32
}

type winMsg struct {
	hwnd    uintptr
	message uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	pt      winPoint
}

// ListDevices enumerates Windows Raw Input keyboard and mouse devices.
func ListDevices() ([]DeviceInfo, error) {
	var count uint32
	elemSize := unsafe.Sizeof(rawInputDeviceList{})
	ret, _, err := procGetRawInputDeviceList.Call(0, uintptr(unsafe.Pointer(&count)), elemSize)
	if int32(ret) == -1 {
		return nil, fmt.Errorf("GetRawInputDeviceList(count): %w", err)
	}
	if count == 0 {
		return nil, nil
	}

	list := make([]rawInputDeviceList, count)
	ret, _, err = procGetRawInputDeviceList.Call(
		uintptr(unsafe.Pointer(&list[0])),
		uintptr(unsafe.Pointer(&count)),
		elemSize,
	)
	if int32(ret) == -1 {
		return nil, fmt.Errorf("GetRawInputDeviceList: %w", err)
	}

	var out []DeviceInfo
	for i := uint32(0); i < uint32(ret) && i < uint32(len(list)); i++ {
		entry := list[i]
		if entry.dwType != rimTypeKeyboard && entry.dwType != rimTypeMouse {
			continue
		}
		info, ok := inspectRawDevice(entry.hDevice, entry.dwType)
		if ok {
			out = append(out, info)
		}
	}
	return out, nil
}

// Capture listens to Windows Raw Input events and emits matching InputEvents until ctx is canceled.
func Capture(ctx context.Context, opts Options, emit func(protocol.InputEvent)) error {
	if opts.Grab && opts.Logger != nil {
		opts.Logger.Printf("note: --grab is only supported on Linux; using Raw Input device filtering on Windows")
	}

	errCh := make(chan error, 1)
	hwndCh := make(chan uintptr, 1)

	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()

		errCh <- runRawInputLoop(opts, emit, hwndCh)
	}()

	var hwnd uintptr
	select {
	case hwnd = <-hwndCh:
	case err := <-errCh:
		return err
	case <-ctx.Done():
		select {
		case hwnd = <-hwndCh:
			if hwnd != 0 {
				_, _, _ = procPostMessageW.Call(hwnd, wmClose, 0, 0)
			}
		default:
		}
		return <-errCh
	}

	go func() {
		<-ctx.Done()
		if hwnd != 0 {
			_, _, _ = procPostMessageW.Call(hwnd, wmClose, 0, 0)
		}
	}()

	err := <-errCh
	if ctx.Err() != nil {
		return nil
	}
	return err
}

func runRawInputLoop(opts Options, emit func(protocol.InputEvent), hwndCh chan<- uintptr) error {
	hInst, _, _ := procGetModuleHandleW.Call(0)
	classNameStr := fmt.Sprintf("ClickerLanRawInput_%d_%d", os.Getpid(), uintptr(unsafe.Pointer(&opts)))
	className, err := syscall.UTF16PtrFromString(classNameStr)
	if err != nil {
		return err
	}

	var mu sync.Mutex
	deviceCache := make(map[uintptr]cachedRawDevice)
	var seq atomic.Uint64

	resolveDevice := func(hDev uintptr, devType uint32) (DeviceInfo, bool) {
		mu.Lock()
		if cached, ok := deviceCache[hDev]; ok {
			mu.Unlock()
			return cached.info, cached.matched
		}
		mu.Unlock()

		info, ok := inspectRawDevice(hDev, devType)
		matched := ok && MatchesDeviceFilter(info, opts.DeviceFilter)

		mu.Lock()
		deviceCache[hDev] = cachedRawDevice{info: info, matched: matched}
		mu.Unlock()

		if matched && opts.Logger != nil {
			opts.Logger.Printf("listening on %s [%s] (type=%s)", info.Name, info.VIDPID(), info.Type)
		}
		return info, matched
	}

	// Pre-populate known devices for immediate feedback.
	if devs, derr := ListDevices(); derr == nil {
		matchedAny := false
		for _, d := range devs {
			if MatchesDeviceFilter(d, opts.DeviceFilter) {
				matchedAny = true
				if opts.Logger != nil {
					opts.Logger.Printf("found matching input device: %s [%s] (type=%s)", d.Name, d.VIDPID(), d.Type)
				}
			}
		}
		if !matchedAny && opts.DeviceFilter != "" && opts.Logger != nil {
			opts.Logger.Printf("waiting for input device matching %q...", opts.DeviceFilter)
		}
	}

	rawBuf := make([]byte, 256)
	wndProc := syscall.NewCallback(func(hwnd uintptr, msg uint32, wParam, lParam uintptr) uintptr {
		switch msg {
		case wmInput:
			var size uint32
			hdrSize := uint32(unsafe.Sizeof(rawInputHeader{}))
			ret, _, _ := procGetRawInputData.Call(lParam, ridInput, 0, uintptr(unsafe.Pointer(&size)), uintptr(hdrSize))
			if int32(ret) == -1 || size == 0 {
				return 0
			}
			if int(size) > len(rawBuf) {
				rawBuf = make([]byte, size)
			}
			ret, _, _ = procGetRawInputData.Call(lParam, ridInput, uintptr(unsafe.Pointer(&rawBuf[0])), uintptr(unsafe.Pointer(&size)), uintptr(hdrSize))
			if int32(ret) == -1 {
				return 0
			}
			hdr := (*rawInputHeader)(unsafe.Pointer(&rawBuf[0]))
			info, ok := resolveDevice(hdr.hDevice, hdr.dwType)
			if !ok {
				return 0
			}

			payload := rawBuf[hdrSize:size]
			switch hdr.dwType {
			case rimTypeKeyboard:
				if len(payload) < int(unsafe.Sizeof(rawKeyboard{})) {
					return 0
				}
				kb := (*rawKeyboard)(unsafe.Pointer(&payload[0]))
				k, ok := keymap.FromWindowsRawKey(kb.VKey, kb.MakeCode, kb.Flags)
				if !ok || !opts.ShouldEmitKey(k) {
					return 0
				}
				action := protocol.ActionDown
				if kb.Flags&riKeyBreak != 0 {
					action = protocol.ActionUp
				}
				emit(protocol.InputEvent{
					Kind:   protocol.EventKey,
					Key:    k,
					Action: action,
					Seq:    seq.Add(1),
					Device: info.Name,
				})
			case rimTypeMouse:
				if len(payload) < int(unsafe.Sizeof(rawMouse{})) {
					return 0
				}
				ms := (*rawMouse)(unsafe.Pointer(&payload[0]))
				emitWindowsMouseEvents(ms, info.Name, opts, &seq, emit)
			}
			return 0

		case wmClose:
			_, _, _ = procDestroyWindow.Call(hwnd)
			return 0

		case wmDestroy:
			_, _, _ = procPostQuitMessage.Call(0)
			return 0
		}
		ret, _, _ := procDefWindowProcW.Call(hwnd, uintptr(msg), wParam, lParam)
		return ret
	})

	wc := wndClassExW{
		cbSize:        uint32(unsafe.Sizeof(wndClassExW{})),
		lpfnWndProc:   wndProc,
		hInstance:     hInst,
		lpszClassName: className,
	}
	atom, _, regErr := procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))
	if atom == 0 {
		return fmt.Errorf("RegisterClassExW: %w", regErr)
	}
	defer procUnregisterClassW.Call(uintptr(unsafe.Pointer(className)), hInst)

	hwnd, _, createErr := procCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(className)),
		uintptr(unsafe.Pointer(className)),
		0,
		0, 0, 0, 0,
		hwndMessage,
		0,
		hInst,
		0,
	)
	if hwnd == 0 {
		return fmt.Errorf("CreateWindowExW: %w", createErr)
	}

	devices := []rawInputDevice{
		{usUsagePage: 0x01, usUsage: 0x06, dwFlags: ridevInputSink, hwndTarget: hwnd}, // Keyboard
		{usUsagePage: 0x01, usUsage: 0x02, dwFlags: ridevInputSink, hwndTarget: hwnd}, // Mouse
	}
	okReg, _, regDevErr := procRegisterRawInputDevs.Call(
		uintptr(unsafe.Pointer(&devices[0])),
		uintptr(len(devices)),
		unsafe.Sizeof(rawInputDevice{}),
	)
	if okReg == 0 {
		_, _, _ = procDestroyWindow.Call(hwnd)
		return fmt.Errorf("RegisterRawInputDevices: %w", regDevErr)
	}

	hwndCh <- hwnd

	var msg winMsg
	for {
		ret, _, gerr := procGetMessageW.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		if int32(ret) == -1 {
			return fmt.Errorf("GetMessageW: %w", gerr)
		}
		if ret == 0 {
			return nil
		}
		_, _, _ = procTranslateMessage.Call(uintptr(unsafe.Pointer(&msg)))
		_, _, _ = procDispatchMessageW.Call(uintptr(unsafe.Pointer(&msg)))
	}
}

type cachedRawDevice struct {
	info    DeviceInfo
	matched bool
}

func emitWindowsMouseEvents(ms *rawMouse, devName string, opts Options, seq *atomic.Uint64, emit func(protocol.InputEvent)) {
	flags := ms.usButtonFlags
	emitBtn := func(flag uint16, key protocol.Key, action protocol.KeyAction) {
		if flags&flag == 0 || !opts.ShouldEmitKey(key) {
			return
		}
		emit(protocol.InputEvent{
			Kind:   protocol.EventKey,
			Key:    key,
			Action: action,
			Seq:    seq.Add(1),
			Device: devName,
		})
	}

	emitBtn(riMouseLeftButtonDown, protocol.KeyMouseLeft, protocol.ActionDown)
	emitBtn(riMouseLeftButtonUp, protocol.KeyMouseLeft, protocol.ActionUp)
	emitBtn(riMouseRightButtonDown, protocol.KeyMouseRight, protocol.ActionDown)
	emitBtn(riMouseRightButtonUp, protocol.KeyMouseRight, protocol.ActionUp)
	emitBtn(riMouseMiddleButtonDown, protocol.KeyMouseMiddle, protocol.ActionDown)
	emitBtn(riMouseMiddleButtonUp, protocol.KeyMouseMiddle, protocol.ActionUp)
	emitBtn(riMouseButton4Down, protocol.KeyMouseBack, protocol.ActionDown)
	emitBtn(riMouseButton4Up, protocol.KeyMouseBack, protocol.ActionUp)
	emitBtn(riMouseButton5Down, protocol.KeyMouseForward, protocol.ActionDown)
	emitBtn(riMouseButton5Up, protocol.KeyMouseForward, protocol.ActionUp)

	if opts.IncludeScroll {
		if flags&riMouseWheel != 0 {
			delta := int32(int16(ms.usButtonData)) / 120
			if delta != 0 {
				emit(protocol.InputEvent{
					Kind:   protocol.EventScroll,
					DeltaY: delta,
					Seq:    seq.Add(1),
					Device: devName,
				})
			}
		}
		if flags&riMouseHWheel != 0 {
			delta := int32(int16(ms.usButtonData)) / 120
			if delta != 0 {
				emit(protocol.InputEvent{
					Kind:   protocol.EventScroll,
					DeltaX: delta,
					Seq:    seq.Add(1),
					Device: devName,
				})
			}
		}
	}
}

func inspectRawDevice(hDev uintptr, devType uint32) (DeviceInfo, bool) {
	info := DeviceInfo{
		ID: fmt.Sprintf("0x%x", hDev),
	}
	switch devType {
	case rimTypeKeyboard:
		info.Type = "keyboard"
	case rimTypeMouse:
		info.Type = "mouse"
	default:
		info.Type = "hid"
	}

	var nameLen uint32
	_, _, _ = procGetRawInputDeviceInfoW.Call(hDev, ridiDeviceName, 0, uintptr(unsafe.Pointer(&nameLen)))
	if nameLen > 0 {
		buf := make([]uint16, nameLen+1)
		ret, _, _ := procGetRawInputDeviceInfoW.Call(hDev, ridiDeviceName, uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&nameLen)))
		if int32(ret) > 0 {
			devPath := syscall.UTF16ToString(buf)
			info.ID = devPath
			info.VendorID, info.ProductID = parseVIDPIDFromPath(devPath)
			if product := queryHIDProductString(devPath); product != "" {
				info.Name = product
			}
		}
	}

	if info.Name == "" {
		if info.VendorID != 0 || info.ProductID != 0 {
			info.Name = fmt.Sprintf("HID %s (%s)", info.Type, info.VIDPID())
		} else {
			info.Name = fmt.Sprintf("HID %s", info.Type)
		}
	}
	return info, true
}

func parseVIDPIDFromPath(path string) (vid, pid uint16) {
	upper := strings.ToUpper(path)
	if idx := strings.Index(upper, "VID_"); idx >= 0 && idx+8 <= len(upper) {
		if v, err := strconv.ParseUint(upper[idx+4:idx+8], 16, 16); err == nil {
			vid = uint16(v)
		}
	}
	if idx := strings.Index(upper, "PID_"); idx >= 0 && idx+8 <= len(upper) {
		if p, err := strconv.ParseUint(upper[idx+4:idx+8], 16, 16); err == nil {
			pid = uint16(p)
		}
	}
	return vid, pid
}

func queryHIDProductString(devPath string) string {
	pathPtr, err := syscall.UTF16PtrFromString(devPath)
	if err != nil {
		return ""
	}
	handle, _, _ := procCreateFileW.Call(
		uintptr(unsafe.Pointer(pathPtr)),
		0,
		fileShareRead|fileShareWrite,
		0,
		openExisting,
		0,
		0,
	)
	if handle == 0 || handle == invalidHandle {
		return ""
	}
	defer procCloseHandle.Call(handle)

	var buf [128]uint16
	ok, _, _ := procHidGetProductString.Call(handle, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)*2))
	if ok == 0 {
		return ""
	}
	return strings.TrimSpace(syscall.UTF16ToString(buf[:]))
}
