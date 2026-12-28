// Copyright (c) 2026 Neomantra Corp.

// Package teaconsole adapts [ntconsole] to Bubble Tea v2: it turns key and
// paste messages into [ntconsole.Key]s and wakes a program when the console's
// log changes. It is the only package in the module that imports Bubble Tea.
//
// A host feeds [KeyFrom] and [PasteFrom] results to [ntconsole.Model.Update]
// and [MouseFrom] results to [ntconsole.Model.Mouse], draws
// [ntconsole.RenderTerm] in its View, keeps a [Wait] command armed so output
// from goroutines repaints the screen, and after each Update or Mouse
// returns [Copy]'s command, which writes a requested copy to the clipboard.
package teaconsole

import (
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"

	"nimbleterminal.dev/ntconsole"
)

// specialKeys maps Bubble Tea's special key codes to ntconsole's.
var specialKeys = map[rune]rune{
	tea.KeyEnter:     ntconsole.KeyEnter,
	tea.KeyKpEnter:   ntconsole.KeyEnter,
	tea.KeyTab:       ntconsole.KeyTab,
	tea.KeyBackspace: ntconsole.KeyBackspace,
	tea.KeyDelete:    ntconsole.KeyDelete,
	tea.KeyEscape:    ntconsole.KeyEsc,
	tea.KeyUp:        ntconsole.KeyUp,
	tea.KeyDown:      ntconsole.KeyDown,
	tea.KeyLeft:      ntconsole.KeyLeft,
	tea.KeyRight:     ntconsole.KeyRight,
	tea.KeyHome:      ntconsole.KeyHome,
	tea.KeyEnd:       ntconsole.KeyEnd,
	tea.KeyPgUp:      ntconsole.KeyPgUp,
	tea.KeyPgDown:    ntconsole.KeyPgDown,
}

// KeyFrom converts a key press. Shift, alt (and meta) and ctrl are kept as
// modifiers. A key that types text becomes that text, so "A" and "~" match
// their own names whatever the keyboard layout reports for Code and shift;
// a shifted key reported without text (shift+a, shift+1) types its
// ShiftedCode ("A", "!").
// Keys ntconsole has no name for (function keys, media keys, bare modifiers)
// become the zero Key, which the editor declines.
//
// Repeat is Bubble Tea's IsRepeat. A terminal that can report it does so only if
// the View asks, with ReportEventTypes in its KeyboardEnhancements. For keys that
// type text it takes ReportAllKeysAsEscapeCodes as well, and with that
// ReportAssociatedText. A program that asks questions needs them (see
// [ntconsole.Model.Ask]), or a held key can answer one.
func KeyFrom(msg tea.KeyPressMsg) ntconsole.Key {
	k := keyFrom(msg)
	k.Repeat = msg.IsRepeat
	return k
}

// keyFrom is KeyFrom without Repeat.
func keyFrom(msg tea.KeyPressMsg) ntconsole.Key {
	var mod ntconsole.Mod
	if msg.Mod&tea.ModShift != 0 {
		mod |= ntconsole.ModShift
	}
	if msg.Mod&(tea.ModAlt|tea.ModMeta) != 0 {
		mod |= ntconsole.ModAlt
	}
	if msg.Mod&tea.ModCtrl != 0 {
		mod |= ntconsole.ModCtrl
	}
	if code, ok := specialKeys[msg.Code]; ok {
		return ntconsole.Key{Code: code, Mod: mod}
	}
	if mod&(ntconsole.ModCtrl|ntconsole.ModAlt) == 0 {
		if msg.Text != "" {
			r, _ := utf8.DecodeRuneInString(msg.Text)
			return ntconsole.Key{Code: r, Text: msg.Text}
		}
		// Some terminals report shift+a as the base key, shift and the
		// shifted key, without text: type the shifted key.
		if r := msg.ShiftedCode; mod&ntconsole.ModShift != 0 && r > 0 && r <= unicode.MaxRune && unicode.IsPrint(r) {
			return ntconsole.Key{Code: r, Text: string(r)}
		}
	}
	if msg.Code > unicode.MaxRune || msg.Code <= 0 {
		return ntconsole.Key{}
	}
	return ntconsole.Key{Code: msg.Code, Mod: mod, Text: msg.Text}
}

// PasteFrom converts a bracketed paste into a paste Key.
func PasteFrom(msg tea.PasteMsg) ntconsole.Key {
	return ntconsole.Key{Paste: true, Text: msg.Content}
}

// ChangedMsg tells the program that the log changed, so it should repaint.
type ChangedMsg struct{}

// Wait returns a command that blocks until l changes and then yields a
// [ChangedMsg]. The host re-arms it after each ChangedMsg:
//
//	case teaconsole.ChangedMsg:
//	    return m, teaconsole.Wait(m.console.Log)
func Wait(l *ntconsole.Log) tea.Cmd {
	ch := l.Changed()
	return func() tea.Msg {
		<-ch
		return ChangedMsg{}
	}
}

// MouseFrom converts a mouse message for a console whose top-left cell is
// (x0, y0) on the screen. Presses and drags of the left button, any
// release, and the wheel up and down convert; ok is false for the rest
// (other buttons, motion with no button down). Time is now.
func MouseFrom(msg tea.MouseMsg, x0, y0 int) (ev ntconsole.Mouse, ok bool) {
	ms := msg.Mouse()
	ev = ntconsole.Mouse{X: ms.X - x0, Y: ms.Y - y0, Time: time.Now()}
	switch msg.(type) {
	case tea.MouseClickMsg:
		if ms.Button != tea.MouseLeft {
			return ev, false
		}
		ev.Action = ntconsole.MousePress
	case tea.MouseMotionMsg:
		if ms.Button != tea.MouseLeft {
			return ev, false
		}
		ev.Action = ntconsole.MouseDrag
	case tea.MouseReleaseMsg:
		ev.Action = ntconsole.MouseRelease
	case tea.MouseWheelMsg:
		switch ms.Button {
		case tea.MouseWheelUp:
			ev.Action = ntconsole.MouseWheelUp
		case tea.MouseWheelDown:
			ev.Action = ntconsole.MouseWheelDown
		default:
			return ev, false
		}
	default:
		return ev, false
	}
	return ev, true
}

// Copier is something with text to copy: an [ntconsole.Model], or a console
// built around one.
type Copier interface {
	TakeCopy() (text string, ok bool)
}

// Copy takes the copy m requested (see [ntconsole.Model.TakeCopy]) and
// returns Bubble Tea's clipboard command for it, which writes the system
// clipboard with OSC 52, and the text. With nothing requested it returns
// nil and "". Whether the terminal lets a program write the clipboard
// cannot be known.
func Copy(m Copier) (tea.Cmd, string) {
	text, ok := m.TakeCopy()
	if !ok {
		return nil, ""
	}
	return tea.SetClipboard(text), text
}

// Status reports one console's state transitions over OSC 7501. Keep one
// per host and call Update on the Bubble Tea update goroutine.
type Status struct {
	App  string
	last string
}

// Update returns a terminal command on the first observation and each
// change. A question takes precedence over background work.
func (s *Status) Update(busy, asking bool) tea.Cmd {
	state := "idle"
	if asking {
		state = "blocked"
	} else if busy {
		state = "working"
	}
	if s.last == state {
		return nil
	}
	s.last = state
	app := s.App
	if app == "" || strings.IndexFunc(app, func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("._-", r))
	}) >= 0 {
		app = "ntconsole"
	}
	return tea.Raw("\x1b]7501;state=" + state + ":app=" + app + ":id=console\x1b\\")
}
