package keymap

import (
	"testing"

	"clicker-lan/internal/protocol"
)

func isMouseKey(k protocol.Key) bool {
	switch k {
	case protocol.KeyMouseLeft, protocol.KeyMouseRight, protocol.KeyMouseMiddle, protocol.KeyMouseBack, protocol.KeyMouseForward:
		return true
	default:
		return false
	}
}

func TestLinuxKeymapRoundTrip(t *testing.T) {
	for _, k := range protocol.AllKeys() {
		code, ok := ToLinuxCode(k)
		if !ok {
			t.Fatalf("ToLinuxCode(%q) missing", k)
		}
		got, ok := FromLinuxCode(code)
		if !ok || got != k {
			t.Fatalf("FromLinuxCode(%d) = %q, %v; want %q", code, got, ok, k)
		}
	}
}

func TestWindowsKeymapRoundTrip(t *testing.T) {
	for _, k := range protocol.AllKeys() {
		if isMouseKey(k) {
			continue
		}
		vk, _, ok := ToWindowsVK(k)
		if !ok {
			t.Fatalf("ToWindowsVK(%q) missing", k)
		}
		var flags uint16
		var makeCode uint16
		switch k {
		case protocol.KeyRightShift:
			vk, makeCode = 0x10, 0x36
		case protocol.KeyLeftShift:
			vk, makeCode = 0x10, 0x2A
		case protocol.KeyRightCtrl:
			vk, flags = 0x11, winRIKeyE0
		case protocol.KeyLeftCtrl:
			vk, flags = 0x11, 0
		case protocol.KeyRightAlt:
			vk, flags = 0x12, winRIKeyE0
		case protocol.KeyLeftAlt:
			vk, flags = 0x12, 0
		}
		got, ok := FromWindowsRawKey(vk, makeCode, flags)
		if !ok || got != k {
			t.Fatalf("FromWindowsRawKey(vk=0x%x, make=0x%x, flags=0x%x) = %q, %v; want %q", vk, makeCode, flags, got, ok, k)
		}
	}
}
