// Copyright (c) 2026 Neomantra Corp.

package teaconsole

import (
	"fmt"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"nimbleterminal.dev/ntconsole"
)

// Copy is for anything with a copy to take, a console built around a Model too.
var _ Copier = (*ntconsole.Model)(nil)

func TestTeaKeyFrom(t *testing.T) {
	cases := []struct {
		name string
		msg  tea.KeyPressMsg
		want string
		text string
	}{
		{"ctrl+a", tea.KeyPressMsg{Code: 'a', Mod: tea.ModCtrl}, "ctrl+a", ""},
		{"alt+f", tea.KeyPressMsg{Code: 'f', Mod: tea.ModAlt}, "alt+f", ""},
		{"meta is alt", tea.KeyPressMsg{Code: 'f', Mod: tea.ModMeta}, "alt+f", ""},
		{"shift+up", tea.KeyPressMsg{Code: tea.KeyUp, Mod: tea.ModShift}, "shift+up", ""},
		{"ctrl+home", tea.KeyPressMsg{Code: tea.KeyHome, Mod: tea.ModCtrl}, "ctrl+home", ""},
		{"enter", tea.KeyPressMsg{Code: tea.KeyEnter}, "enter", ""},
		{"keypad enter", tea.KeyPressMsg{Code: tea.KeyKpEnter}, "enter", ""},
		{"esc", tea.KeyPressMsg{Code: tea.KeyEscape}, "esc", ""},
		{"backspace", tea.KeyPressMsg{Code: tea.KeyBackspace}, "backspace", ""},
		{"pgup", tea.KeyPressMsg{Code: tea.KeyPgUp}, "pgup", ""},
		{"tilde", tea.KeyPressMsg{Code: '~', Text: "~"}, "~", "~"},
		{"shifted letter", tea.KeyPressMsg{Code: 'a', ShiftedCode: 'A', Mod: tea.ModShift, Text: "A"}, "A", "A"},
		{"shift no text", tea.KeyPressMsg{Code: 'a', ShiftedCode: 'A', Mod: tea.ModShift}, "A", "A"},
		{"shift digit no text", tea.KeyPressMsg{Code: '1', ShiftedCode: '!', Mod: tea.ModShift}, "!", "!"},
		{"shift no shifted code", tea.KeyPressMsg{Code: 'a', Mod: tea.ModShift}, "shift+a", ""},
		{"ctrl+shift keeps the binding", tea.KeyPressMsg{Code: 'a', ShiftedCode: 'A', Mod: tea.ModCtrl | tea.ModShift}, "ctrl+shift+a", ""},
		{"ctrl+shift+up", tea.KeyPressMsg{Code: tea.KeyUp, Mod: tea.ModCtrl | tea.ModShift}, "ctrl+shift+up", ""},
		{"ctrl+shift+down", tea.KeyPressMsg{Code: tea.KeyDown, Mod: tea.ModCtrl | tea.ModShift}, "ctrl+shift+down", ""},
		{"space", tea.KeyPressMsg{Code: tea.KeySpace, Text: " "}, "space", " "},
		{"rune", tea.KeyPressMsg{Code: 'q', Text: "q"}, "q", "q"},
		{"wide text", tea.KeyPressMsg{Code: '漢', Text: "漢"}, "漢", "漢"},
		{"function key", tea.KeyPressMsg{Code: tea.KeyF1}, "", ""},
		{"bare modifier", tea.KeyPressMsg{Code: tea.KeyLeftShift, Mod: tea.ModShift}, "", ""},
	}
	for _, c := range cases {
		k := KeyFrom(c.msg)
		if got := k.String(); got != c.want {
			t.Errorf("%s: String = %q, want %q", c.name, got, c.want)
		}
		if k.Text != c.text {
			t.Errorf("%s: Text = %q, want %q", c.name, k.Text, c.text)
		}
		if k.Paste {
			t.Errorf("%s: Paste set", c.name)
		}
	}

	p := PasteFrom(tea.PasteMsg{Content: "a\nb"})
	if !p.Paste || p.Text != "a\nb" || p.String() != "paste" {
		t.Errorf("PasteFrom = %+v", p)
	}
}

// A held key that repeats is told from a new press, and is otherwise the same
// key.
func TestTeaRepeat(t *testing.T) {
	for _, msg := range []tea.KeyPressMsg{
		{Code: 'y', Text: "y"},
		{Code: tea.KeyEnter},
		{Code: 'a', ShiftedCode: 'A', Mod: tea.ModShift},
		{Code: 'a', Mod: tea.ModCtrl},
	} {
		first := KeyFrom(msg)
		msg.IsRepeat = true
		held := KeyFrom(msg)
		if first.Repeat || !held.Repeat {
			t.Errorf("%s: Repeat = %v then %v, want false then true", first, first.Repeat, held.Repeat)
		}
		if held.String() != first.String() {
			t.Errorf("held %q is named %q", first, held)
		}
	}
}

// An unmapped key must never type anything.
func TestTeaUnmappedKeyTypesNothing(t *testing.T) {
	m, _ := ntconsole.New(ntconsole.Options{})
	for _, code := range []rune{tea.KeyF1, tea.KeyLeftShift, tea.KeyInsert, tea.KeyMediaPlay} {
		if m.Update(KeyFrom(tea.KeyPressMsg{Code: code})) {
			t.Errorf("code %U handled", code)
		}
	}
	if m.Editor.Value() != "" {
		t.Errorf("typed %q", m.Editor.Value())
	}
}

func TestTeaKeysDriveModel(t *testing.T) {
	m, _ := ntconsole.New(ntconsole.Options{Prompt: "> ", Slash: true})
	for _, r := range "/help " {
		m.Update(KeyFrom(tea.KeyPressMsg{Code: r, Text: string(r)}))
	}
	m.Update(KeyFrom(tea.KeyPressMsg{Code: tea.KeyEnter}))
	if lines, _ := m.Log.Lines(); len(lines) < 2 {
		t.Errorf("help did not run: %d lines", len(lines))
	}
	m.Update(PasteFrom(tea.PasteMsg{Content: "pasted"}))
	if got := m.Editor.Value(); got != "pasted" {
		t.Errorf("paste = %q", got)
	}
}

func TestWait(t *testing.T) {
	l := ntconsole.NewLog(10)
	cmd := Wait(l)
	done := make(chan tea.Msg, 1)
	go func() { done <- cmd() }()
	select {
	case <-done:
		t.Fatal("Wait returned before a change")
	case <-time.After(20 * time.Millisecond):
	}
	l.Add(ntconsole.KindOutput, "x")
	select {
	case msg := <-done:
		if _, ok := msg.(ChangedMsg); !ok {
			t.Errorf("msg = %T", msg)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Wait did not return after a change")
	}
	// Re-armed, it waits for the next change.
	l.Add(ntconsole.KindOutput, "y")
	if msg := Wait(l)(); msg != (ChangedMsg{}) {
		t.Errorf("re-armed msg = %v", msg)
	}
}

func TestMouseFromAndCopy(t *testing.T) {
	cases := []struct {
		name string
		msg  tea.MouseMsg
		ok   bool
		want ntconsole.MouseAction
	}{
		{"left press", tea.MouseClickMsg{X: 5, Y: 4, Button: tea.MouseLeft}, true, ntconsole.MousePress},
		{"right press", tea.MouseClickMsg{X: 5, Y: 4, Button: tea.MouseRight}, false, 0},
		{"left drag", tea.MouseMotionMsg{X: 5, Y: 4, Button: tea.MouseLeft}, true, ntconsole.MouseDrag},
		{"bare motion", tea.MouseMotionMsg{X: 5, Y: 4}, false, 0},
		{"release", tea.MouseReleaseMsg{X: 5, Y: 4}, true, ntconsole.MouseRelease},
		{"wheel up", tea.MouseWheelMsg{X: 5, Y: 4, Button: tea.MouseWheelUp}, true, ntconsole.MouseWheelUp},
		{"wheel down", tea.MouseWheelMsg{X: 5, Y: 4, Button: tea.MouseWheelDown}, true, ntconsole.MouseWheelDown},
		{"wheel left", tea.MouseWheelMsg{X: 5, Y: 4, Button: tea.MouseWheelLeft}, false, 0},
	}
	for _, c := range cases {
		ev, ok := MouseFrom(c.msg, 2, 1)
		if ok != c.ok || (ok && (ev.Action != c.want || ev.X != 3 || ev.Y != 3 || ev.Time.IsZero())) {
			t.Errorf("%s: MouseFrom = %+v, %v", c.name, ev, ok)
		}
	}

	m, _ := ntconsole.New(ntconsole.Options{Prompt: "> "})
	if cmd, text := Copy(m); cmd != nil || text != "" {
		t.Fatal("Copy with nothing requested")
	}
	m.Log.Add(ntconsole.KindOutput, "copy this")
	s := m.Screen()
	// The log line is on row 2 of a 20×4 console: rows 0-2 log, 3 prompt.
	for _, msg := range []tea.MouseMsg{
		tea.MouseClickMsg{X: 10, Y: 12, Button: tea.MouseLeft},
		tea.MouseMotionMsg{X: 18, Y: 12, Button: tea.MouseLeft},
		tea.MouseReleaseMsg{X: 18, Y: 12},
	} {
		ev, _ := MouseFrom(msg, 10, 10)
		if !m.Mouse(ev, s, 20, 4, nil) {
			t.Fatalf("%v not used", msg)
		}
	}
	cmd, text := Copy(m)
	if cmd == nil || text != "copy this" {
		t.Fatalf("Copy = %v, %q", cmd != nil, text)
	}
	if got := fmt.Sprintf("%T", cmd()); !strings.Contains(got, "setClipboardMsg") {
		t.Errorf("Copy's command yields %s, want bubbletea's clipboard message", got)
	}
}

func TestStatus(t *testing.T) {
	s := Status{App: "game"}
	for _, step := range []struct {
		busy, asking bool
		state        string
	}{{true, false, "working"}, {true, true, "blocked"}, {false, true, ""}, {false, false, "idle"}, {false, false, ""}} {
		cmd := s.Update(step.busy, step.asking)
		if step.state == "" {
			if cmd != nil {
				t.Fatal("repeated status")
			}
			continue
		}
		want := "\x1b]7501;state=" + step.state + ":app=game:id=console\x1b\\"
		if cmd == nil || cmd().(tea.RawMsg).Msg != want {
			t.Fatalf("expected %q", want)
		}
	}
}
