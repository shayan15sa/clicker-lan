//go:build windows

package inject

import (
	"fmt"
	"sync"
	"syscall"
	"unsafe"

	"clicker-lan/internal/keymap"
	"clicker-lan/internal/protocol"
)

const (
	winInputMouse    = 0
	winInputKeyboard = 1

	keyEventFExtendedKey = 0x0001
	keyEventFKeyUp       = 0x0002

	mouseEventFLeftDown   = 0x0002
	mouseEventFLeftUp     = 0x0004
	mouseEventFRightDown  = 0x0008
	mouseEventFRightUp    = 0x0010
	mouseEventFMiddleDown = 0x0020
	mouseEventFMiddleUp   = 0x0040
	mouseEventFXDown      = 0x0080
	mouseEventFXUp        = 0x0100
	mouseEventFWheel      = 0x0800
	mouseEventFHWheel     = 0x1000

	xButton1   = 0x0001
	xButton2   = 0x0002
	wheelDelta = 120

	mapVKToVSC = 0
)

var (
	user32          = syscall.NewLazyDLL("user32.dll")
	procSendInput   = user32.NewProc("SendInput")
	procMapVirtualK = user32.NewProc("MapVirtualKeyW")
)

type winMouseInput struct {
	dx          int32
	dy          int32
	mouseData   uint32
	dwFlags     uint32
	time        uint32
	dwExtraInfo uintptr
}

type winKeyboardInput struct {
	wVk         uint16
	wScan       uint16
	dwFlags     uint32
	time        uint32
	dwExtraInfo uintptr
}

type winMouseInputEvent struct {
	inputType uint32
	mi        winMouseInput
}

type winKeyboardInputEvent struct {
	inputType uint32
	ki        winKeyboardInput
	_pad      [8]byte
}

type windowsInjector struct {
	mu sync.Mutex
}

// NewSystem creates a Windows SendInput-based injector.
func NewSystem() (Injector, error) {
	if err := procSendInput.Find(); err != nil {
		return nil, fmt.Errorf("user32 SendInput unavailable: %w", err)
	}
	return &windowsInjector{}, nil
}

func (w *windowsInjector) Inject(ev protocol.InputEvent) error {
	w.mu.Lock()
	defer w.mu.Unlock()

	switch ev.Kind {
	case protocol.EventKey:
		if isMouseButton(ev.Key) {
			return w.injectMouseButton(ev.Key, ev.Action)
		}
		return w.injectKeyboard(ev.Key, ev.Action)
	case protocol.EventScroll:
		if ev.DeltaY != 0 {
			if err := sendMouseInput(winMouseInput{
				mouseData: uint32(ev.DeltaY * wheelDelta),
				dwFlags:   mouseEventFWheel,
			}); err != nil {
				return err
			}
		}
		if ev.DeltaX != 0 {
			if err := sendMouseInput(winMouseInput{
				mouseData: uint32(ev.DeltaX * wheelDelta),
				dwFlags:   mouseEventFHWheel,
			}); err != nil {
				return err
			}
		}
		return nil
	default:
		return unsupportedEventErr(ev)
	}
}

func (w *windowsInjector) Close() error {
	return nil
}

func isMouseButton(k protocol.Key) bool {
	switch k {
	case protocol.KeyMouseLeft, protocol.KeyMouseRight, protocol.KeyMouseMiddle, protocol.KeyMouseBack, protocol.KeyMouseForward:
		return true
	default:
		return false
	}
}

func (w *windowsInjector) injectMouseButton(k protocol.Key, action protocol.KeyAction) error {
	var downFlag, upFlag, data uint32
	switch k {
	case protocol.KeyMouseLeft:
		downFlag, upFlag = mouseEventFLeftDown, mouseEventFLeftUp
	case protocol.KeyMouseRight:
		downFlag, upFlag = mouseEventFRightDown, mouseEventFRightUp
	case protocol.KeyMouseMiddle:
		downFlag, upFlag = mouseEventFMiddleDown, mouseEventFMiddleUp
	case protocol.KeyMouseBack:
		downFlag, upFlag, data = mouseEventFXDown, mouseEventFXUp, xButton1
	case protocol.KeyMouseForward:
		downFlag, upFlag, data = mouseEventFXDown, mouseEventFXUp, xButton2
	default:
		return fmt.Errorf("unknown mouse button %q", k)
	}

	switch action {
	case protocol.ActionDown:
		return sendMouseInput(winMouseInput{mouseData: data, dwFlags: downFlag})
	case protocol.ActionUp:
		return sendMouseInput(winMouseInput{mouseData: data, dwFlags: upFlag})
	case protocol.ActionTap:
		if err := sendMouseInput(winMouseInput{mouseData: data, dwFlags: downFlag}); err != nil {
			return err
		}
		return sendMouseInput(winMouseInput{mouseData: data, dwFlags: upFlag})
	default:
		return fmt.Errorf("unsupported action %q", action)
	}
}

func (w *windowsInjector) injectKeyboard(k protocol.Key, action protocol.KeyAction) error {
	vk, extended, ok := keymap.ToWindowsVK(k)
	if !ok {
		return fmt.Errorf("unmapped key %q", k)
	}
	scanRet, _, _ := procMapVirtualK.Call(uintptr(vk), uintptr(mapVKToVSC))
	scan := uint16(scanRet)

	var baseFlags uint32
	if extended {
		baseFlags |= keyEventFExtendedKey
	}

	switch action {
	case protocol.ActionDown:
		return sendKeyboardInput(winKeyboardInput{wVk: vk, wScan: scan, dwFlags: baseFlags})
	case protocol.ActionUp:
		return sendKeyboardInput(winKeyboardInput{wVk: vk, wScan: scan, dwFlags: baseFlags | keyEventFKeyUp})
	case protocol.ActionTap:
		if err := sendKeyboardInput(winKeyboardInput{wVk: vk, wScan: scan, dwFlags: baseFlags}); err != nil {
			return err
		}
		return sendKeyboardInput(winKeyboardInput{wVk: vk, wScan: scan, dwFlags: baseFlags | keyEventFKeyUp})
	default:
		return fmt.Errorf("unsupported action %q", action)
	}
}

func sendMouseInput(mi winMouseInput) error {
	evt := winMouseInputEvent{
		inputType: winInputMouse,
		mi:        mi,
	}
	ret, _, err := procSendInput.Call(
		1,
		uintptr(unsafe.Pointer(&evt)),
		unsafe.Sizeof(evt),
	)
	if ret != 1 {
		return fmt.Errorf("SendInput(mouse) failed: %w", err)
	}
	return nil
}

func sendKeyboardInput(ki winKeyboardInput) error {
	evt := winKeyboardInputEvent{
		inputType: winInputKeyboard,
		ki:        ki,
	}
	ret, _, err := procSendInput.Call(
		1,
		uintptr(unsafe.Pointer(&evt)),
		unsafe.Sizeof(evt),
	)
	if ret != 1 {
		return fmt.Errorf("SendInput(keyboard) failed: %w", err)
	}
	return nil
}
