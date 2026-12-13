package keymap

import "clicker-lan/internal/protocol"

var linuxKeyToCanonical = map[uint16]protocol.Key{
	1:   protocol.KeyEscape,
	2:   protocol.Key1,
	3:   protocol.Key2,
	4:   protocol.Key3,
	5:   protocol.Key4,
	6:   protocol.Key5,
	7:   protocol.Key6,
	8:   protocol.Key7,
	9:   protocol.Key8,
	10:  protocol.Key9,
	11:  protocol.Key0,
	12:  protocol.KeyMinus,
	13:  protocol.KeyEqual,
	14:  protocol.KeyBackspace,
	15:  protocol.KeyTab,
	16:  protocol.KeyQ,
	17:  protocol.KeyW,
	18:  protocol.KeyE,
	19:  protocol.KeyR,
	20:  protocol.KeyT,
	21:  protocol.KeyY,
	22:  protocol.KeyU,
	23:  protocol.KeyI,
	24:  protocol.KeyO,
	25:  protocol.KeyP,
	26:  protocol.KeyLeftBracket,
	27:  protocol.KeyRightBracket,
	28:  protocol.KeyEnter,
	29:  protocol.KeyLeftCtrl,
	30:  protocol.KeyA,
	31:  protocol.KeyS,
	32:  protocol.KeyD,
	33:  protocol.KeyF,
	34:  protocol.KeyG,
	35:  protocol.KeyH,
	36:  protocol.KeyJ,
	37:  protocol.KeyK,
	38:  protocol.KeyL,
	39:  protocol.KeySemicolon,
	40:  protocol.KeyQuote,
	41:  protocol.KeyGrave,
	42:  protocol.KeyLeftShift,
	43:  protocol.KeyBackslash,
	44:  protocol.KeyZ,
	45:  protocol.KeyX,
	46:  protocol.KeyC,
	47:  protocol.KeyV,
	48:  protocol.KeyB,
	49:  protocol.KeyN,
	50:  protocol.KeyM,
	51:  protocol.KeyComma,
	52:  protocol.KeyPeriod,
	53:  protocol.KeySlash,
	54:  protocol.KeyRightShift,
	56:  protocol.KeyLeftAlt,
	57:  protocol.KeySpace,
	58:  protocol.KeyCapsLock,
	59:  protocol.KeyF1,
	60:  protocol.KeyF2,
	61:  protocol.KeyF3,
	62:  protocol.KeyF4,
	63:  protocol.KeyF5,
	64:  protocol.KeyF6,
	65:  protocol.KeyF7,
	66:  protocol.KeyF8,
	67:  protocol.KeyF9,
	68:  protocol.KeyF10,
	87:  protocol.KeyF11,
	88:  protocol.KeyF12,
	97:  protocol.KeyRightCtrl,
	100: protocol.KeyRightAlt,
	102: protocol.KeyHome,
	103: protocol.KeyUp,
	104: protocol.KeyPageUp,
	105: protocol.KeyLeft,
	106: protocol.KeyRight,
	107: protocol.KeyEnd,
	108: protocol.KeyDown,
	109: protocol.KeyPageDown,
	110: protocol.KeyInsert,
	111: protocol.KeyDelete,
	113: protocol.KeyVolumeMute,
	114: protocol.KeyVolumeDown,
	115: protocol.KeyVolumeUp,
	125: protocol.KeyLeftMeta,
	126: protocol.KeyRightMeta,
	163: protocol.KeyMediaNext,
	164: protocol.KeyMediaPlayPause,
	165: protocol.KeyMediaPrev,

	0x110: protocol.KeyMouseLeft,
	0x111: protocol.KeyMouseRight,
	0x112: protocol.KeyMouseMiddle,
	0x113: protocol.KeyMouseBack,
	0x114: protocol.KeyMouseForward,
}

var canonicalToLinuxKey map[protocol.Key]uint16

func init() {
	canonicalToLinuxKey = make(map[protocol.Key]uint16, len(linuxKeyToCanonical))
	for code, key := range linuxKeyToCanonical {
		canonicalToLinuxKey[key] = code
	}
}

// FromLinuxCode converts a Linux evdev key/button code to a canonical Key.
func FromLinuxCode(code uint16) (protocol.Key, bool) {
	k, ok := linuxKeyToCanonical[code]
	return k, ok
}

// ToLinuxCode converts a canonical Key to a Linux evdev key/button code.
func ToLinuxCode(key protocol.Key) (uint16, bool) {
	code, ok := canonicalToLinuxKey[key]
	return code, ok
}

// AllLinuxCodes returns all mapped Linux evdev codes for registering uinput capabilities.
func AllLinuxCodes() []uint16 {
	codes := make([]uint16, 0, len(linuxKeyToCanonical))
	for code := range linuxKeyToCanonical {
		codes = append(codes, code)
	}
	return codes
}
