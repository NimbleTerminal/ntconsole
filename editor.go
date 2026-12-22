// Copyright (c) 2026 Neomantra Corp.

package ntconsole

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/charmbracelet/x/ansi"
)

// killRingSize is the most entries the kill ring keeps.
const killRingSize = 16

// EventKind is the outcome of [Editor.Update].
type EventKind uint8

// Event kinds.
const (
	// EventNone means the editor handled the key (or it changed nothing).
	EventNone EventKind = iota
	// EventSubmit means the user pressed the submit key. Text is the line.
	EventSubmit
	// EventCancel means the user pressed the cancel key.
	EventCancel
	// EventDeclined means the editor does not use the key, so the caller may.
	EventDeclined
)

// Event is the result of one [Editor.Update].
type Event struct {
	Kind EventKind
	Text string
}

// lastAction is what the previous key did, for kill-run and yank-pop logic.
type lastAction uint8

const (
	actOther lastAction = iota
	actKillBack
	actKillFwd
	actYank
)

// Editor is a single-line text editor with a cursor over graphemes and an
// emacs-style kill ring. It holds no terminal state: [Editor.Line] returns
// the semantic line and the cursor's byte offset for a renderer to draw.
type Editor struct {
	Prompt      string
	Placeholder string
	// CharLimit caps the line's length in graphemes. Zero means no limit.
	CharLimit int
	KeyMap    EditorKeyMap

	text   []string // graphemes
	cursor int      // index into text, 0..len(text)

	ring      []string // oldest first; the top is the last entry
	last      lastAction
	yankStart int // grapheme index where the last yank begins
	yankLen   int // graphemes inserted by the last yank
	yankIdx   int // ring index (from the top) of the last yank
}

// NewEditor returns an empty editor with the default key map.
func NewEditor() *Editor {
	return &Editor{KeyMap: DefaultEditorKeyMap()}
}

// Update applies one key. A paste inserts its text as one line: each run of
// line breaks becomes a space, and those at its ends are dropped.
// Keys the editor does not bind return EventDeclined.
func (e *Editor) Update(k Key) Event {
	if k.Paste {
		e.last = actOther
		e.insert(splitGraphemes(oneLine(k.Text)))
		return Event{}
	}
	km := &e.KeyMap
	switch {
	case km.Submit.Matches(k):
		e.last = actOther
		return Event{Kind: EventSubmit, Text: e.Value()}
	case km.Cancel.Matches(k):
		e.last = actOther
		return Event{Kind: EventCancel}
	case km.Clear.Matches(k):
		e.last = actOther
		if len(e.text) == 0 {
			return Event{Kind: EventDeclined}
		}
		e.text, e.cursor = nil, 0
		return Event{}
	case km.Left.Matches(k):
		e.last = actOther
		e.SetCursor(e.cursor - 1)
	case km.Right.Matches(k):
		e.last = actOther
		e.SetCursor(e.cursor + 1)
	case km.WordLeft.Matches(k):
		e.last = actOther
		e.cursor = e.wordLeft()
	case km.WordRight.Matches(k):
		e.last = actOther
		e.cursor = e.wordRight()
	case km.Home.Matches(k):
		e.last = actOther
		e.cursor = 0
	case km.End.Matches(k):
		e.last = actOther
		e.cursor = len(e.text)
	case km.Backspace.Matches(k):
		e.last = actOther
		if e.cursor > 0 {
			e.remove(e.cursor-1, e.cursor)
		}
	case km.Delete.Matches(k):
		e.last = actOther
		if e.cursor < len(e.text) {
			e.remove(e.cursor, e.cursor+1)
		}
	case km.DeleteWordBack.Matches(k):
		e.killBack(e.wordLeft(), e.cursor)
	case km.DeleteWordFwd.Matches(k):
		e.killFwd(e.cursor, e.wordRight())
	case km.KillToStart.Matches(k):
		e.killBack(0, e.cursor)
	case km.KillToEnd.Matches(k):
		e.killFwd(e.cursor, len(e.text))
	case km.Yank.Matches(k):
		e.yank()
	case km.YankPop.Matches(k):
		e.yankPop()
	default:
		s := printable(k)
		if s == "" {
			return Event{Kind: EventDeclined}
		}
		e.last = actOther
		e.insert(splitGraphemes(oneLine(s)))
	}
	return Event{}
}

// printable returns the text a key types, or "" if it types none.
func printable(k Key) string {
	if k.Mod&(ModCtrl|ModAlt) != 0 {
		return ""
	}
	if k.Text != "" {
		return k.Text
	}
	if k.Code >= ' ' && k.Code != 0x7f {
		return string(k.Code)
	}
	return ""
}

// Value returns the line's text.
func (e *Editor) Value() string { return strings.Join(e.text, "") }

// SetValue replaces the line, made one line as a paste is and truncated to
// CharLimit, and puts the cursor at the end.
func (e *Editor) SetValue(s string) {
	e.last = actOther
	e.text = splitGraphemes(oneLine(s))
	if e.CharLimit > 0 && len(e.text) > e.CharLimit {
		e.text = e.text[:e.CharLimit]
	}
	e.cursor = len(e.text)
}

// Cursor returns the cursor position as a grapheme index, 0 to the number of
// graphemes in the line.
func (e *Editor) Cursor() int { return e.cursor }

// SetCursor moves the cursor to grapheme index n, clamped to the line.
func (e *Editor) SetCursor(n int) {
	e.cursor = max(0, min(n, len(e.text)))
}

// Reset empties the line and cursor. The kill ring is kept.
func (e *Editor) Reset() {
	e.text, e.cursor, e.last = nil, 0, actOther
}

// Line returns the prompt (RolePrompt) followed by the text (RoleNormal), or
// by the placeholder (RoleMuted) when the line is empty. cursorByte is the
// cursor's byte offset into the line's text. The line is never wrapped or
// truncated.
func (e *Editor) Line() (l Line, cursorByte int) {
	if e.Prompt != "" {
		l = append(l, Span{Text: e.Prompt, Role: RolePrompt})
		cursorByte = len(e.Prompt)
	}
	if len(e.text) == 0 {
		if e.Placeholder != "" {
			l = append(l, Span{Text: e.Placeholder, Role: RoleMuted})
		}
		return l, cursorByte
	}
	l = append(l, Span{Text: e.Value(), Role: RoleNormal})
	for _, g := range e.text[:e.cursor] {
		cursorByte += len(g)
	}
	return l, cursorByte
}

// insert adds graphemes at the cursor, up to CharLimit.
func (e *Editor) insert(gs []string) {
	if e.CharLimit > 0 {
		room := max(0, e.CharLimit-len(e.text))
		if len(gs) > room {
			gs = gs[:room]
		}
	}
	if len(gs) == 0 {
		return
	}
	e.text = append(e.text[:e.cursor], append(gs, e.text[e.cursor:]...)...)
	e.cursor += len(gs)
}

// remove deletes graphemes [from, to) and moves the cursor to from if it was
// at or after to.
func (e *Editor) remove(from, to int) {
	e.text = append(e.text[:from], e.text[to:]...)
	switch {
	case e.cursor >= to:
		e.cursor -= to - from
	case e.cursor > from:
		e.cursor = from
	}
}

// isWord reports whether a grapheme is part of a word (a letter or digit).
func isWord(g string) bool {
	r, _ := utf8.DecodeRuneInString(g)
	return unicode.IsLetter(r) || unicode.IsDigit(r)
}

// wordLeft returns the index of the start of the word at or before the cursor.
func (e *Editor) wordLeft() int {
	i := e.cursor
	for i > 0 && !isWord(e.text[i-1]) {
		i--
	}
	for i > 0 && isWord(e.text[i-1]) {
		i--
	}
	return i
}

// wordRight returns the index of the end of the word at or after the cursor.
func (e *Editor) wordRight() int {
	i := e.cursor
	for i < len(e.text) && !isWord(e.text[i]) {
		i++
	}
	for i < len(e.text) && isWord(e.text[i]) {
		i++
	}
	return i
}

// killBack kills [from, to) as a backward kill: consecutive backward kills
// prepend to the top ring entry.
func (e *Editor) killBack(from, to int) {
	e.kill(from, to, actKillBack)
}

// killFwd kills [from, to) as a forward kill: consecutive forward kills
// append to the top ring entry.
func (e *Editor) killFwd(from, to int) {
	e.kill(from, to, actKillFwd)
}

func (e *Editor) kill(from, to int, dir lastAction) {
	if from >= to {
		return
	}
	killed := strings.Join(e.text[from:to], "")
	switch {
	case e.last == dir && len(e.ring) > 0 && dir == actKillBack:
		e.ring[len(e.ring)-1] = killed + e.ring[len(e.ring)-1]
	case e.last == dir && len(e.ring) > 0:
		e.ring[len(e.ring)-1] += killed
	default:
		if len(e.ring) == killRingSize {
			e.ring = append(e.ring[:0], e.ring[1:]...)
		}
		e.ring = append(e.ring, killed)
	}
	e.remove(from, to)
	e.last = dir
}

// ringEntry returns the entry n places below the top.
func (e *Editor) ringEntry(n int) string {
	return e.ring[len(e.ring)-1-n]
}

func (e *Editor) yank() {
	if len(e.ring) == 0 {
		return
	}
	before := len(e.text)
	e.yankStart = e.cursor
	e.insert(splitGraphemes(e.ringEntry(0)))
	e.yankLen = len(e.text) - before
	e.yankIdx = 0
	e.last = actYank
}

func (e *Editor) yankPop() {
	if e.last != actYank {
		return
	}
	e.remove(e.yankStart, e.yankStart+e.yankLen)
	e.cursor = e.yankStart
	e.yankIdx = (e.yankIdx + 1) % len(e.ring)
	before := len(e.text)
	e.insert(splitGraphemes(e.ringEntry(e.yankIdx)))
	e.yankLen = len(e.text) - before
}

// oneLine replaces each run of line breaks in s with one space, and drops
// those at its ends.
func oneLine(s string) string {
	if !strings.ContainsAny(s, "\r\n") {
		return s
	}
	return strings.Join(strings.FieldsFunc(s, func(r rune) bool { return r == '\r' || r == '\n' }), " ")
}

// splitGraphemes splits s into grapheme clusters.
func splitGraphemes(s string) []string {
	var gs []string
	for s != "" {
		g, _ := ansi.FirstGraphemeCluster(s, ansi.GraphemeWidth)
		if g == "" { // defensive: never loop forever
			g = s[:1]
		}
		gs = append(gs, g)
		s = s[len(g):]
	}
	return gs
}
