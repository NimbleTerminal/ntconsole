// Copyright (c) 2026 Neomantra Corp.

package ntconsole

import (
	"reflect"
	"testing"
)

func typeText(e *Editor, s string) {
	for _, r := range s {
		e.Update(Key{Code: r, Text: string(r)})
	}
}

func ctrl(r rune) Key { return Key{Code: r, Mod: ModCtrl} }
func alt(r rune) Key  { return Key{Code: r, Mod: ModAlt} }

func TestEditorInsertMoveDelete(t *testing.T) {
	e := NewEditor()
	typeText(e, "hello world")
	if got := e.Value(); got != "hello world" || e.Cursor() != 11 {
		t.Fatalf("after typing: %q cursor %d", got, e.Cursor())
	}
	e.Update(alt('b'))
	if e.Cursor() != 6 {
		t.Fatalf("alt+b cursor = %d, want 6", e.Cursor())
	}
	e.Update(ctrl('w'))
	if e.Value() != "world" || e.Cursor() != 0 {
		t.Fatalf("ctrl+w: %q cursor %d", e.Value(), e.Cursor())
	}
	e.Update(ctrl('e'))
	e.Update(ctrl('u'))
	if e.Value() != "" {
		t.Fatalf("ctrl+u: %q", e.Value())
	}
	want := []string{"hello ", "world"}
	if !reflect.DeepEqual(e.ring, want) {
		t.Fatalf("ring = %q, want %q", e.ring, want)
	}
}

func TestEditorWordsAndDeletes(t *testing.T) {
	e := NewEditor()
	e.SetValue("ab, cd9 ef")
	e.Update(alt('b'))
	e.Update(alt('b'))
	if e.Cursor() != 4 {
		t.Fatalf("alt+b twice: cursor %d, want 4", e.Cursor())
	}
	e.Update(alt('f'))
	if e.Cursor() != 7 {
		t.Fatalf("alt+f: cursor %d, want 7", e.Cursor())
	}
	e.Update(Key{Code: KeyBackspace})
	if e.Value() != "ab, cd ef" || e.Cursor() != 6 {
		t.Fatalf("backspace: %q %d", e.Value(), e.Cursor())
	}
	e.Update(ctrl('d'))
	if e.Value() != "ab, cdef" {
		t.Fatalf("ctrl+d: %q", e.Value())
	}
	e.Update(Key{Code: KeyHome})
	e.Update(Key{Code: KeyRight})
	e.Update(Key{Code: KeyDelete})
	if e.Value() != "a, cdef" || e.Cursor() != 1 {
		t.Fatalf("delete: %q %d", e.Value(), e.Cursor())
	}
	e.Update(alt('d'))
	if e.Value() != "a" {
		t.Fatalf("alt+d: %q", e.Value())
	}
	// Edges are no-ops.
	e.Update(Key{Code: KeyDelete})
	e.Update(Key{Code: KeyRight})
	e.Update(Key{Code: KeyEnd})
	e.Update(Key{Code: KeyBackspace})
	e.Update(Key{Code: KeyBackspace})
	if e.Value() != "" || e.Cursor() != 0 {
		t.Fatalf("edges: %q %d", e.Value(), e.Cursor())
	}
}

func TestEditorKillRingYankPop(t *testing.T) {
	e := NewEditor()
	e.SetValue("a b c")
	e.SetCursor(1)
	e.Update(ctrl('k')) // kills " b c"
	if e.Value() != "a" {
		t.Fatalf("ctrl+k: %q", e.Value())
	}
	e.SetValue("xy z")
	e.SetCursor(2)
	e.Update(ctrl('k')) // kills " z"; SetValue broke the run only if last reset
	if got := e.ring[len(e.ring)-1]; got != " z" {
		t.Fatalf("top = %q, want %q", got, " z")
	}
	e.SetValue("")
	e.Update(ctrl('y'))
	if e.Value() != " z" {
		t.Fatalf("yank: %q", e.Value())
	}
	e.Update(alt('y'))
	if e.Value() != " b c" {
		t.Fatalf("yank-pop: %q", e.Value())
	}
	e.Update(alt('y')) // wraps to the top again
	if e.Value() != " z" {
		t.Fatalf("yank-pop wrap: %q", e.Value())
	}
	// alt+y not after a yank does nothing.
	e.Update(Key{Code: KeyLeft})
	e.Update(alt('y'))
	if e.Value() != " z" {
		t.Fatalf("stray alt+y: %q", e.Value())
	}

	// Consecutive kills in one direction append (fwd) or prepend (back).
	e = NewEditor()
	e.SetValue("one two three")
	e.SetCursor(0)
	e.Update(alt('d'))
	e.Update(alt('d'))
	e.Update(ctrl('k'))
	if len(e.ring) != 1 || e.ring[0] != "one two three" {
		t.Fatalf("forward run: %q", e.ring)
	}
	e.Reset()
	e.SetValue("one two three")
	e.Update(ctrl('w'))
	e.Update(ctrl('w'))
	if len(e.ring) != 2 || e.ring[1] != "two three" || e.Value() != "one " {
		t.Fatalf("backward run: %q %q", e.ring, e.Value())
	}
	// A kill in the other direction starts a new entry.
	e.SetCursor(0)
	e.Update(ctrl('k'))
	if len(e.ring) != 3 || e.ring[2] != "one " {
		t.Fatalf("direction change: %q", e.ring)
	}
}

func TestEditorKillRingBound(t *testing.T) {
	e := NewEditor()
	for i := range 20 {
		e.SetValue(string(rune('a' + i)))
		e.Update(ctrl('u'))
	}
	if len(e.ring) != killRingSize || e.ring[0] != "e" || e.ring[killRingSize-1] != "t" {
		t.Fatalf("ring = %q", e.ring)
	}
}

func TestEditorSubmitCancelClear(t *testing.T) {
	e := NewEditor()
	typeText(e, "x")
	if ev := e.Update(Key{Code: KeyEnter}); ev != (Event{Kind: EventSubmit, Text: "x"}) {
		t.Fatalf("enter: %+v", ev)
	}
	if e.Value() != "x" {
		t.Fatalf("line should be kept after submit, got %q", e.Value())
	}
	if ev := e.Update(Key{Code: KeyEsc}); ev.Kind != EventCancel {
		t.Fatalf("esc: %+v", ev)
	}
	if ev := e.Update(ctrl('c')); ev.Kind != EventNone || e.Value() != "" {
		t.Fatalf("ctrl+c non-empty: %+v %q", ev, e.Value())
	}
	if ev := e.Update(ctrl('c')); ev.Kind != EventDeclined {
		t.Fatalf("ctrl+c empty: %+v", ev)
	}
	for _, k := range []Key{{Code: KeyUp}, {Code: KeyTab}, ctrl('z'), alt('x'), {Code: KeyPgUp}} {
		if ev := e.Update(k); ev.Kind != EventDeclined {
			t.Errorf("%s: %+v, want declined", k, ev)
		}
	}
}

func TestEditorGraphemes(t *testing.T) {
	e := NewEditor()
	typeText(e, "a")
	for _, g := range []string{"é", "é", "漢", "👍🏽"} {
		e.Update(Key{Text: g})
	}
	if len(e.text) != 5 {
		t.Fatalf("graphemes = %q", e.text)
	}
	e.Update(Key{Code: KeyLeft})
	if e.Cursor() != 4 {
		t.Fatalf("left: %d", e.Cursor())
	}
	e.Update(Key{Code: KeyRight})
	e.Update(Key{Code: KeyBackspace})
	if e.Value() != "aéé漢" {
		t.Fatalf("backspace removed less than the whole emoji: %q", e.Value())
	}
	e.Update(Key{Code: KeyBackspace})
	e.Update(Key{Code: KeyBackspace})
	if e.Value() != "aé" {
		t.Fatalf("after backspaces: %q", e.Value())
	}
	e.Update(Key{Code: KeyLeft})
	e.Update(Key{Code: KeyDelete})
	if e.Value() != "a" {
		t.Fatalf("delete: %q", e.Value())
	}
}

func TestEditorLine(t *testing.T) {
	e := NewEditor()
	e.Prompt = "> "
	e.Placeholder = "type here"
	l, c := e.Line()
	want := Line{{"> ", RolePrompt}, {"type here", RoleMuted}}
	if !reflect.DeepEqual(l, want) || c != 2 {
		t.Fatalf("empty: %v %d", l, c)
	}
	typeText(e, "ab")
	e.SetCursor(1)
	l, c = e.Line()
	want = Line{{"> ", RolePrompt}, {"ab", RoleNormal}}
	if !reflect.DeepEqual(l, want) || c != 3 {
		t.Fatalf("text: %v %d", l, c)
	}
	e.SetValue("a漢b")
	e.SetCursor(2)
	if _, c = e.Line(); c != 2+1+3 {
		t.Fatalf("multibyte cursorByte = %d", c)
	}
	e.Prompt = ""
	e.SetValue("")
	e.Placeholder = ""
	if l, c = e.Line(); len(l) != 0 || c != 0 {
		t.Fatalf("fully empty: %v %d", l, c)
	}
}

func TestEditorPasteAndLimit(t *testing.T) {
	e := NewEditor()
	e.Update(Key{Paste: true, Text: "a\nb"})
	if e.Value() != "a b" {
		t.Fatalf("paste: %q", e.Value())
	}
	// A run of line breaks is one space, and those at the ends are dropped:
	// a line copied whole pastes without a trailing space.
	e.Update(Key{Paste: true, Text: "\nx\r\n\r\ny\n"})
	if e.Value() != "a bx y" {
		t.Fatalf("paste crlf: %q", e.Value())
	}

	e = NewEditor()
	e.CharLimit = 3
	e.Update(Key{Paste: true, Text: "abcdef"})
	typeText(e, "z")
	if e.Value() != "abc" {
		t.Fatalf("limit: %q", e.Value())
	}
	e.SetValue("12345")
	if e.Value() != "123" {
		t.Fatalf("SetValue limit: %q", e.Value())
	}
	e.Update(ctrl('u'))
	e.CharLimit = 2
	e.Update(ctrl('y'))
	if e.Value() != "12" {
		t.Fatalf("yank limit: %q", e.Value())
	}
}

func TestBindingMatches(t *testing.T) {
	b := Binding{"left", "ctrl+b"}
	if !b.Matches(Key{Code: KeyLeft}) || !b.Matches(ctrl('b')) || b.Matches(Key{Code: 'b'}) {
		t.Fatal("binding match")
	}
	if (Binding{}).Matches(ctrl('b')) {
		t.Fatal("empty binding matches")
	}
}

// A byte that is not UTF-8 is a character of its own.
func TestEditorInvalidUTF8(t *testing.T) {
	e := NewEditor()
	e.SetValue("a\xc5b\xe6\xff")
	if e.Cursor() != 5 {
		t.Errorf("%d characters, want 5", e.Cursor())
	}
	e.Update(Key{Code: KeyLeft})
	e.Update(Key{Code: KeyLeft})
	e.Update(Key{Code: KeyBackspace})
	if got, want := e.Value(), "a\xc5\xe6\xff"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
