// Copyright (c) 2026 Neomantra Corp.

package ntconsole

// Mod is a set of modifier flags on a [Key].
type Mod uint8

// Modifier flags.
const (
	ModShift Mod = 1 << iota
	ModAlt
	ModCtrl
)

// Special key codes. They are negative so they never collide with a rune.
const (
	KeyEnter rune = -1 - iota
	KeyTab
	KeyBackspace
	KeyDelete
	KeyEsc
	KeyUp
	KeyDown
	KeyLeft
	KeyRight
	KeyHome
	KeyEnd
	KeyPgUp
	KeyPgDown
)

// Key is one input event, independent of any terminal or UI toolkit. Code is
// a rune or one of the special Key* codes. Text holds printable input, or the
// pasted text when Paste is set. Repeat is set while a held key repeats, if
// the input can tell; it is not part of the key's name. Only questions look at it:
// a repeating key does not answer one (see [Model.Ask]), and the key that did
// does nothing while it goes on repeating.
type Key struct {
	Code   rune
	Text   string
	Mod    Mod
	Paste  bool
	Repeat bool
}

var keyNames = map[rune]string{
	KeyEnter:     "enter",
	KeyTab:       "tab",
	KeyBackspace: "backspace",
	KeyDelete:    "delete",
	KeyEsc:       "esc",
	KeyUp:        "up",
	KeyDown:      "down",
	KeyLeft:      "left",
	KeyRight:     "right",
	KeyHome:      "home",
	KeyEnd:       "end",
	KeyPgUp:      "pgup",
	KeyPgDown:    "pgdown",
}

// String returns the key's binding name, such as "ctrl+a", "alt+f",
// "shift+up", "enter", "space", "a" or "~". Modifiers come first in the order
// ctrl, alt, shift. A paste is "paste". KeyMap bindings match on these names.
func (k Key) String() string {
	if k.Paste {
		return "paste"
	}
	var name string
	switch {
	case k.Code == ' ':
		name = "space"
	case k.Code > 0:
		name = string(k.Code)
	case k.Code < 0:
		name = keyNames[k.Code]
	default:
		name = k.Text
	}
	prefix := ""
	if k.Mod&ModCtrl != 0 {
		prefix += "ctrl+"
	}
	if k.Mod&ModAlt != 0 {
		prefix += "alt+"
	}
	if k.Mod&ModShift != 0 {
		prefix += "shift+"
	}
	return prefix + name
}
