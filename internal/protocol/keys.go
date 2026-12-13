package protocol

// Key represents a platform-independent key or mouse button identifier.
type Key string

const (
	// Navigation & Presenter keys
	KeyPageUp    Key = "PageUp"
	KeyPageDown  Key = "PageDown"
	KeyLeft      Key = "Left"
	KeyRight     Key = "Right"
	KeyUp        Key = "Up"
	KeyDown      Key = "Down"
	KeyHome      Key = "Home"
	KeyEnd       Key = "End"
	KeyInsert    Key = "Insert"
	KeyDelete    Key = "Delete"
	KeySpace     Key = "Space"
	KeyEnter     Key = "Enter"
	KeyEscape    Key = "Escape"
	KeyTab       Key = "Tab"
	KeyBackspace Key = "Backspace"
	KeyCapsLock  Key = "CapsLock"

	// Function keys
	KeyF1  Key = "F1"
	KeyF2  Key = "F2"
	KeyF3  Key = "F3"
	KeyF4  Key = "F4"
	KeyF5  Key = "F5"
	KeyF6  Key = "F6"
	KeyF7  Key = "F7"
	KeyF8  Key = "F8"
	KeyF9  Key = "F9"
	KeyF10 Key = "F10"
	KeyF11 Key = "F11"
	KeyF12 Key = "F12"

	// Letters
	KeyA Key = "A"
	KeyB Key = "B"
	KeyC Key = "C"
	KeyD Key = "D"
	KeyE Key = "E"
	KeyF Key = "F"
	KeyG Key = "G"
	KeyH Key = "H"
	KeyI Key = "I"
	KeyJ Key = "J"
	KeyK Key = "K"
	KeyL Key = "L"
	KeyM Key = "M"
	KeyN Key = "N"
	KeyO Key = "O"
	KeyP Key = "P"
	KeyQ Key = "Q"
	KeyR Key = "R"
	KeyS Key = "S"
	KeyT Key = "T"
	KeyU Key = "U"
	KeyV Key = "V"
	KeyW Key = "W"
	KeyX Key = "X"
	KeyY Key = "Y"
	KeyZ Key = "Z"

	// Digits
	Key0 Key = "0"
	Key1 Key = "1"
	Key2 Key = "2"
	Key3 Key = "3"
	Key4 Key = "4"
	Key5 Key = "5"
	Key6 Key = "6"
	Key7 Key = "7"
	Key8 Key = "8"
	Key9 Key = "9"

	// Punctuation
	KeyPeriod       Key = "Period"
	KeyComma        Key = "Comma"
	KeyMinus        Key = "Minus"
	KeyEqual        Key = "Equal"
	KeySlash        Key = "Slash"
	KeySemicolon    Key = "Semicolon"
	KeyQuote        Key = "Quote"
	KeyLeftBracket  Key = "LeftBracket"
	KeyRightBracket Key = "RightBracket"
	KeyBackslash    Key = "Backslash"
	KeyGrave        Key = "Grave"

	// Modifiers
	KeyLeftShift  Key = "LeftShift"
	KeyRightShift Key = "RightShift"
	KeyLeftCtrl   Key = "LeftCtrl"
	KeyRightCtrl  Key = "RightCtrl"
	KeyLeftAlt    Key = "LeftAlt"
	KeyRightAlt   Key = "RightAlt"
	KeyLeftMeta   Key = "LeftMeta"
	KeyRightMeta  Key = "RightMeta"

	// Media / Volume keys (common on wireless presenters)
	KeyVolumeUp       Key = "VolumeUp"
	KeyVolumeDown     Key = "VolumeDown"
	KeyVolumeMute     Key = "VolumeMute"
	KeyMediaPlayPause Key = "MediaPlayPause"
	KeyMediaNext      Key = "MediaNext"
	KeyMediaPrev      Key = "MediaPrev"

	// Mouse buttons
	KeyMouseLeft    Key = "MouseLeft"
	KeyMouseRight   Key = "MouseRight"
	KeyMouseMiddle  Key = "MouseMiddle"
	KeyMouseBack    Key = "MouseBack"
	KeyMouseForward Key = "MouseForward"
)

var presenterKeys = map[Key]bool{
	KeyPageUp:         true,
	KeyPageDown:       true,
	KeyLeft:           true,
	KeyRight:          true,
	KeyUp:             true,
	KeyDown:           true,
	KeyHome:           true,
	KeyEnd:            true,
	KeySpace:          true,
	KeyEnter:          true,
	KeyEscape:         true,
	KeyTab:            true,
	KeyBackspace:      true,
	KeyF5:             true,
	KeyB:              true,
	KeyN:              true,
	KeyP:              true,
	KeyW:              true,
	KeyPeriod:         true,
	KeyLeftShift:      true,
	KeyRightShift:     true,
	KeyLeftCtrl:       true,
	KeyRightCtrl:      true,
	KeyLeftAlt:        true,
	KeyRightAlt:       true,
	KeyVolumeUp:       true,
	KeyVolumeDown:     true,
	KeyVolumeMute:     true,
	KeyMediaPlayPause: true,
	KeyMediaNext:      true,
	KeyMediaPrev:      true,
	KeyMouseLeft:      true,
	KeyMouseRight:     true,
	KeyMouseMiddle:    true,
	KeyMouseBack:      true,
	KeyMouseForward:   true,
}

// IsPresenterKey reports whether k is commonly emitted by a USB presentation clicker.
func IsPresenterKey(k Key) bool {
	return presenterKeys[k]
}

// AllKeys returns every supported canonical key.
func AllKeys() []Key {
	return []Key{
		KeyPageUp, KeyPageDown, KeyLeft, KeyRight, KeyUp, KeyDown,
		KeyHome, KeyEnd, KeyInsert, KeyDelete, KeySpace, KeyEnter,
		KeyEscape, KeyTab, KeyBackspace, KeyCapsLock,
		KeyF1, KeyF2, KeyF3, KeyF4, KeyF5, KeyF6,
		KeyF7, KeyF8, KeyF9, KeyF10, KeyF11, KeyF12,
		KeyA, KeyB, KeyC, KeyD, KeyE, KeyF, KeyG, KeyH, KeyI, KeyJ,
		KeyK, KeyL, KeyM, KeyN, KeyO, KeyP, KeyQ, KeyR, KeyS, KeyT,
		KeyU, KeyV, KeyW, KeyX, KeyY, KeyZ,
		Key0, Key1, Key2, Key3, Key4, Key5, Key6, Key7, Key8, Key9,
		KeyPeriod, KeyComma, KeyMinus, KeyEqual, KeySlash,
		KeySemicolon, KeyQuote, KeyLeftBracket, KeyRightBracket,
		KeyBackslash, KeyGrave,
		KeyLeftShift, KeyRightShift, KeyLeftCtrl, KeyRightCtrl,
		KeyLeftAlt, KeyRightAlt, KeyLeftMeta, KeyRightMeta,
		KeyVolumeUp, KeyVolumeDown, KeyVolumeMute,
		KeyMediaPlayPause, KeyMediaNext, KeyMediaPrev,
		KeyMouseLeft, KeyMouseRight, KeyMouseMiddle, KeyMouseBack, KeyMouseForward,
	}
}
