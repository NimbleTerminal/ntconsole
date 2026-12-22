// Copyright (c) 2026 Neomantra Corp.

package ntconsole

// Binding is a set of key names, as returned by [Key.String], that trigger
// one action.
type Binding []string

// Matches reports whether k's name is in the binding.
func (b Binding) Matches(k Key) bool {
	name := k.String()
	for _, n := range b {
		if n == name {
			return true
		}
	}
	return false
}

// EditorKeyMap names the key bindings of an [Editor].
type EditorKeyMap struct {
	Left, Right                   Binding
	WordLeft, WordRight           Binding
	Home, End                     Binding
	Backspace, Delete             Binding
	DeleteWordBack, DeleteWordFwd Binding
	KillToEnd, KillToStart        Binding
	Yank, YankPop                 Binding
	Submit, Cancel, Clear         Binding
}

// DefaultEditorKeyMap returns the emacs-flavored default bindings.
func DefaultEditorKeyMap() EditorKeyMap {
	return EditorKeyMap{
		Left:           Binding{"left", "ctrl+b"},
		Right:          Binding{"right", "ctrl+f"},
		WordLeft:       Binding{"alt+b"},
		WordRight:      Binding{"alt+f"},
		Home:           Binding{"home", "ctrl+a"},
		End:            Binding{"end", "ctrl+e"},
		Backspace:      Binding{"backspace"},
		Delete:         Binding{"delete", "ctrl+d"},
		DeleteWordBack: Binding{"ctrl+w"},
		DeleteWordFwd:  Binding{"alt+d"},
		KillToEnd:      Binding{"ctrl+k"},
		KillToStart:    Binding{"ctrl+u"},
		Yank:           Binding{"ctrl+y"},
		YankPop:        Binding{"alt+y"},
		Submit:         Binding{"enter"},
		Cancel:         Binding{"esc"},
		Clear:          Binding{"ctrl+c"},
	}
}
