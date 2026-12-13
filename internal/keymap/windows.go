package keymap

import "clicker-lan/internal/protocol"

const (
	winRIKeyBreak = 0x0001
	winRIKeyE0    = 0x0002
)

var windowsVKToCanonical = map[uint16]protocol.Key{
	0x08: protocol.KeyBackspace,
	0x09: protocol.KeyTab,
	0x0D: protocol.KeyEnter,
	0x14: protocol.KeyCapsLock,
	0x1B: protocol.KeyEscape,
	0x20: protocol.KeySpace,
	0x21: protocol.KeyPageUp,
	0x22: protocol.KeyPageDown,
	0x23: protocol.KeyEnd,
	0x24: protocol.KeyHome,
	0x25: protocol.KeyLeft,
	0x26: protocol.KeyUp,
	0x27: protocol.KeyRight,
	0x28: protocol.KeyDown,
	0x2D: protocol.KeyInsert,
	0x2E: protocol.KeyDelete,

	0x30: protocol.Key0,
	0x31: protocol.Key1,
	0x32: protocol.Key2,
	0x33: protocol.Key3,
	0x34: protocol.Key4,
	0x35: protocol.Key5,
	0x36: protocol.Key6,
	0x37: protocol.Key7,
	0x38: protocol.Key8,
	0x39: protocol.Key9,

	0x41: protocol.KeyA,
	0x42: protocol.KeyB,
	0x43: protocol.KeyC,
	0x44: protocol.KeyD,
	0x45: protocol.KeyE,
	0x46: protocol.KeyF,
	0x47: protocol.KeyG,
	0x48: protocol.KeyH,
	0x49: protocol.KeyI,
	0x4A: protocol.KeyJ,
	0x4B: protocol.KeyK,
	0x4C: protocol.KeyL,
	0x4D: protocol.KeyM,
	0x4E: protocol.KeyN,
	0x4F: protocol.KeyO,
	0x50: protocol.KeyP,
	0x51: protocol.KeyQ,
	0x52: protocol.KeyR,
	0x53: protocol.KeyS,
	0x54: protocol.KeyT,
	0x55: protocol.KeyU,
	0x56: protocol.KeyV,
	0x57: protocol.KeyW,
	0x58: protocol.KeyX,
	0x59: protocol.KeyY,
	0x5A: protocol.KeyZ,

	0x5B: protocol.KeyLeftMeta,
	0x5C: protocol.KeyRightMeta,

	0x70: protocol.KeyF1,
	0x71: protocol.KeyF2,
	0x72: protocol.KeyF3,
	0x73: protocol.KeyF4,
	0x74: protocol.KeyF5,
	0x75: protocol.KeyF6,
	0x76: protocol.KeyF7,
	0x77: protocol.KeyF8,
	0x78: protocol.KeyF9,
	0x79: protocol.KeyF10,
	0x7A: protocol.KeyF11,
	0x7B: protocol.KeyF12,

	0xA0: protocol.KeyLeftShift,
	0xA1: protocol.KeyRightShift,
	0xA2: protocol.KeyLeftCtrl,
	0xA3: protocol.KeyRightCtrl,
	0xA4: protocol.KeyLeftAlt,
	0xA5: protocol.KeyRightAlt,

	0xAD: protocol.KeyVolumeMute,
	0xAE: protocol.KeyVolumeDown,
	0xAF: protocol.KeyVolumeUp,
	0xB0: protocol.KeyMediaNext,
	0xB1: protocol.KeyMediaPrev,
	0xB3: protocol.KeyMediaPlayPause,

	0xBA: protocol.KeySemicolon,
	0xBB: protocol.KeyEqual,
	0xBC: protocol.KeyComma,
	0xBD: protocol.KeyMinus,
	0xBE: protocol.KeyPeriod,
	0xBF: protocol.KeySlash,
	0xC0: protocol.KeyGrave,
	0xDB: protocol.KeyLeftBracket,
	0xDC: protocol.KeyBackslash,
	0xDD: protocol.KeyRightBracket,
	0xDE: protocol.KeyQuote,
}

var canonicalToWindowsVK map[protocol.Key]uint16

var windowsExtendedKeys = map[protocol.Key]bool{
	protocol.KeyPageUp:    true,
	protocol.KeyPageDown:  true,
	protocol.KeyEnd:       true,
	protocol.KeyHome:      true,
	protocol.KeyLeft:      true,
	protocol.KeyUp:        true,
	protocol.KeyRight:     true,
	protocol.KeyDown:      true,
	protocol.KeyInsert:    true,
	protocol.KeyDelete:    true,
	protocol.KeyRightCtrl: true,
	protocol.KeyRightAlt:  true,
	protocol.KeyLeftMeta:  true,
	protocol.KeyRightMeta: true,
}

func init() {
	canonicalToWindowsVK = make(map[protocol.Key]uint16, len(windowsVKToCanonical))
	for vk, key := range windowsVKToCanonical {
		canonicalToWindowsVK[key] = vk
	}
}

// FromWindowsRawKey maps a Windows Raw Input keyboard event (VKey, MakeCode, Flags) to a canonical Key.
func FromWindowsRawKey(vk, makeCode, flags uint16) (protocol.Key, bool) {
	isE0 := flags&winRIKeyE0 != 0
	switch vk {
	case 0x10: // VK_SHIFT
		if makeCode == 0x36 {
			return protocol.KeyRightShift, true
		}
		return protocol.KeyLeftShift, true
	case 0x11: // VK_CONTROL
		if isE0 {
			return protocol.KeyRightCtrl, true
		}
		return protocol.KeyLeftCtrl, true
	case 0x12: // VK_MENU (Alt)
		if isE0 {
			return protocol.KeyRightAlt, true
		}
		return protocol.KeyLeftAlt, true
	}
	k, ok := windowsVKToCanonical[vk]
	return k, ok
}

// ToWindowsVK returns the Windows virtual key code and whether KEYEVENTF_EXTENDEDKEY applies.
func ToWindowsVK(key protocol.Key) (vk uint16, extended bool, ok bool) {
	vk, ok = canonicalToWindowsVK[key]
	if !ok {
		return 0, false, false
	}
	return vk, windowsExtendedKeys[key], true
}
