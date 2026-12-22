// Copyright (c) 2026 Neomantra Corp.

package ntconsole

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"
)

var t0 = time.Date(2026, 11, 16, 12, 0, 0, 0, time.UTC)

// selRig is a console drawn in w×h cells in frame f, driven by mouse events.
type selRig struct {
	t    *testing.T
	m    *Model
	w, h int
	f    *Frame
	now  time.Time
}

func newSelRig(t *testing.T, w, h int, f *Frame, lines ...string) *selRig {
	t.Helper()
	m, err := New(Options{Prompt: "> ", Slash: true})
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range lines {
		m.Log.Add(KindOutput, l)
	}
	return &selRig{t: t, m: m, w: w, h: h, f: f, now: t0}
}

// at returns the cell where needle starts on the screen as drawn, the
// occurrence-th one (from 0) in reading order.
func (r *selRig) at(needle string, occurrence int) (x, y int) {
	r.t.Helper()
	for y, row := range LayoutFramed(r.m.Screen(), r.w, r.h, r.f) {
		text := row.Text()
		for off := 0; ; {
			i := strings.Index(text[off:], needle)
			if i < 0 {
				break
			}
			if occurrence == 0 {
				return ansi.StringWidth(text[:off+i]), y
			}
			occurrence--
			off += i + len(needle)
		}
	}
	r.t.Fatalf("%q not on screen:\n%s", needle, r.dump())
	return 0, 0
}

func (r *selRig) dump() string {
	var b strings.Builder
	for _, row := range LayoutFramed(r.m.Screen(), r.w, r.h, r.f) {
		fmt.Fprintf(&b, "|%s|\n", row.Text())
	}
	return b.String()
}

func (r *selRig) ev(a MouseAction, x, y int) bool {
	r.now = r.now.Add(40 * time.Millisecond)
	return r.m.Mouse(Mouse{Action: a, X: x, Y: y, Time: r.now}, r.m.Screen(), r.w, r.h, r.f)
}

// drag presses at (x0, y0), drags to (x1, y1) and releases there.
func (r *selRig) drag(x0, y0, x1, y1 int) {
	r.t.Helper()
	if !r.ev(MousePress, x0, y0) {
		r.t.Fatalf("press at %d,%d not used", x0, y0)
	}
	r.ev(MouseDrag, x1, y1)
	r.ev(MouseRelease, x1, y1)
}

func (r *selRig) wantSelection(want string) {
	r.t.Helper()
	got, ok := r.m.Selection()
	if !ok || got != want {
		r.t.Fatalf("Selection() = %q, %v; want %q\n%s", got, ok, want, r.dump())
	}
}

func TestSelectionAcrossWrapCopiesOneLine(t *testing.T) {
	r := newSelRig(t, 12, 8, nil, "before", "alpha beta gamma delta", "after")
	x0, y0 := r.at("alpha", 0)
	x1, y1 := r.at("delta", 0)
	if y0 == y1 {
		t.Fatalf("line did not wrap:\n%s", r.dump())
	}
	r.drag(x0, y0, x1+4, y1)
	r.wantSelection("alpha beta gamma delta")
	text, ok := r.m.TakeCopy()
	if !ok || text != "alpha beta gamma delta" {
		t.Fatalf("TakeCopy = %q, %v", text, ok)
	}
	if _, ok := r.m.TakeCopy(); ok {
		t.Fatal("second TakeCopy still has the copy")
	}
}

func TestSelectionAcrossLinesAndPastRowEnd(t *testing.T) {
	r := newSelRig(t, 30, 8, nil, "one two", "three   ", "four")
	x0, y0 := r.at("two", 0)
	_, y1 := r.at("four", 0)
	r.drag(x0, y0, 2, y1) // through "fou"
	r.wantSelection("two\nthree\nfou")
	// Past the end of a row is the end of its text.
	x0, y0 = r.at("one", 0)
	_, y1 = r.at("three", 0)
	r.drag(x0, y0, 25, y1)
	r.wantSelection("one two\nthree")
}

func TestSelectionBackwardDrag(t *testing.T) {
	r := newSelRig(t, 30, 6, nil, "one two three")
	x0, y0 := r.at("three", 0)
	x1, y1 := r.at("two", 0)
	r.drag(x0, y0, x1, y1)
	r.wantSelection("two t")
}

func TestSelectionSurvivesScrollResizeAndOutput(t *testing.T) {
	r := newSelRig(t, 20, 6, nil, "a1", "a2", "pick me please", "a4")
	x0, y0 := r.at("me", 0)
	x1, y1 := r.at("please", 0)
	r.drag(x0, y0, x1+5, y1)
	r.wantSelection("me please")
	for i := range 20 {
		r.m.Log.Add(KindOutput, fmt.Sprintf("new %d", i))
	}
	r.wantSelection("me please") // off screen now
	r.m.Log.ScrollBy(-19)
	r.wantSelection("me please")
	r.w, r.h = 7, 12 // narrower: it wraps differently
	r.wantSelection("me please")
	s := r.m.Screen()
	var marked string
	for _, l := range s.Log {
		for _, sp := range l {
			if sp.Role == RoleSelection {
				marked += sp.Text
			}
		}
	}
	if marked != "me please" {
		t.Fatalf("marked %q", marked)
	}
}

func TestSelectionEvictedAndCleared(t *testing.T) {
	m, _ := New(Options{LogMax: 3})
	r := &selRig{t: t, m: m, w: 20, h: 6, now: t0}
	for _, l := range []string{"first line", "second line", "third"} {
		m.Log.Add(KindOutput, l)
	}
	x0, y0 := r.at("line", 0)
	x1, y1 := r.at("second", 0)
	r.drag(x0, y0, x1+2, y1)
	r.wantSelection("line\nsec")
	m.Log.Add(KindOutput, "fourth") // evicts "first line"
	r.wantSelection("sec")
	m.Log.Add(KindOutput, "fifth") // and "second line"
	if got, ok := m.Selection(); ok {
		t.Fatalf("Selection() after eviction = %q", got)
	}
}

func TestSelectionWordAndLineClicks(t *testing.T) {
	r := newSelRig(t, 40, 6, nil, "open hidden-files/x 12.5 (yes)")
	x, y := r.at("files", 0)
	r.ev(MousePress, x, y)
	r.ev(MouseRelease, x, y)
	if r.m.HasSelection() {
		t.Fatal("a click selected")
	}
	r.ev(MousePress, x, y)
	r.ev(MouseRelease, x, y)
	r.wantSelection("hidden-files/x")
	if text, ok := r.m.TakeCopy(); !ok || text != "hidden-files/x" {
		t.Fatalf("double click copy = %q, %v", text, ok)
	}
	r.ev(MousePress, x, y)
	r.ev(MouseRelease, x, y)
	r.wantSelection("open hidden-files/x 12.5 (yes)")
	// Punctuation is a word of its own; a slow second click is a new click.
	px, py := r.at("(", 0)
	r.ev(MousePress, px, py)
	r.now = r.now.Add(time.Second)
	r.ev(MousePress, px, py)
	if r.m.HasSelection() {
		t.Fatal("slow second click selected")
	}
	r.ev(MousePress, px, py)
	r.wantSelection("(")
}

func TestSelectionWideAndCombining(t *testing.T) {
	r := newSelRig(t, 30, 6, nil, "日本語 café ok")
	x, y := r.at("本", 0)
	// The right half of 本's two cells is 本 too.
	r.drag(x+1, y, x+2, y)
	r.wantSelection("本語")
	cx, cy := r.at("café", 0)
	r.drag(cx+3, cy, cx+3, cy) // e and its accent are one cell
	if r.m.HasSelection() {
		t.Fatal("click selected")
	}
	r.drag(cx, cy, cx+3, cy)
	r.wantSelection("café")
	r.ev(MousePress, cx+3, cy)
	r.ev(MousePress, cx+3, cy)
	r.wantSelection("café")
}

func TestSelectionStreamingPartialLine(t *testing.T) {
	r := newSelRig(t, 30, 6, nil, "done")
	w := r.m.Log.Writer(KindOutput)
	fmt.Fprint(w, "streaming text")
	x0, y0 := r.at("streaming", 0)
	r.drag(x0, y0, x0+20, y0)
	r.wantSelection("streaming text")
	fmt.Fprint(w, " grows")
	r.wantSelection("streaming text") // the anchors were where it ended
	fmt.Fprint(w, "\n")
	r.wantSelection("streaming text")
}

func TestSelectionFramedAndDim(t *testing.T) {
	f := &Frame{Title: "console", Dim: true}
	r := newSelRig(t, 30, 8, f, "inside the frame")
	x0, y0 := r.at("inside", 0)
	if x0 != 1 {
		t.Fatalf("framed text at column %d", x0)
	}
	// From the left edge to past the right edge of the row.
	r.drag(0, y0, 29, y0)
	r.wantSelection("inside the frame")
	found := false
	for _, l := range LayoutFramed(r.m.Screen(), r.w, r.h, f) {
		for _, sp := range l {
			if sp.Role == RoleSelection && sp.Text == "inside the frame" {
				found = true
			}
		}
	}
	if !found {
		t.Fatal("dim frame dropped the selection's role")
	}
	out := RenderTermFramed(r.m.Screen(), r.w, r.h, DefaultTermTheme(), f)
	if !strings.Contains(out, "\x1b[7minside the frame\x1b[m") {
		t.Fatalf("selection not reversed: %q", out)
	}
}

func TestSelectionDragPastEdgesScrolls(t *testing.T) {
	var lines []string
	for i := range 20 {
		lines = append(lines, fmt.Sprintf("line %02d", i))
	}
	r := newSelRig(t, 20, 6, nil, lines...)
	x, y := r.at("line 17", 0)
	x += 6 // on its "7"
	r.ev(MousePress, x, y)
	for range 3 {
		r.ev(MouseDrag, x, -2)
	}
	if _, following := r.m.Log.Lines(); following {
		t.Fatal("drag above did not scroll back")
	}
	if !r.m.DragPastEdge() {
		t.Error("DragPastEdge false past the top")
	}
	r.ev(MouseRelease, x, -2)
	if r.m.DragPastEdge() {
		t.Error("DragPastEdge true after the release")
	}
	got, ok := r.m.Selection()
	if !ok || !strings.HasSuffix(got, "line 17") || !strings.HasPrefix(got, "line ") || strings.Count(got, "\n") < 2 {
		t.Fatalf("Selection() = %q, %v", got, ok)
	}
	// Dragging below scrolls forward again, back to following.
	r.ev(MousePress, x, 0)
	for range 10 {
		r.ev(MouseDrag, x, 10)
	}
	if _, following := r.m.Log.Lines(); !following {
		t.Fatal("drag below did not scroll forward")
	}
}

func TestSelectionWheelEscAndPrompt(t *testing.T) {
	var lines []string
	for i := range 20 {
		lines = append(lines, fmt.Sprintf("line %02d", i))
	}
	r := newSelRig(t, 20, 6, nil, lines...)
	if !r.ev(MouseWheelUp, 3, 2) {
		t.Fatal("wheel not used")
	}
	if _, following := r.m.Log.Lines(); following {
		t.Fatal("wheel up did not scroll")
	}
	r.ev(MouseWheelDown, 3, 2)
	if _, following := r.m.Log.Lines(); !following {
		t.Fatal("wheel down did not follow again")
	}
	if r.ev(MouseWheelUp, 30, 2) || r.ev(MousePress, 3, 9) {
		t.Fatal("events outside the area used")
	}

	x, y := r.at("line 19", 0)
	r.drag(x, y, x+3, y)
	r.wantSelection("line")
	// Esc clears the selection before it closes the menu.
	for _, k := range []Key{{Code: '/', Text: "/"}} {
		r.m.Update(k)
	}
	if !r.m.Busy() {
		t.Fatal("not busy with the menu open")
	}
	if !r.m.Update(Key{Code: KeyEsc}) || r.m.HasSelection() {
		t.Fatal("esc did not clear the selection")
	}
	if !r.m.menu.open {
		t.Fatal("esc closed the menu along with the selection")
	}
	// A press on the prompt row clears a selection and starts none.
	r.drag(x, y, x+3, y)
	r.ev(MousePress, 2, r.h-1)
	r.ev(MouseDrag, 0, y)
	if r.m.HasSelection() {
		t.Fatal("a press on the prompt kept or began a selection")
	}
}

func TestCtxCopyAndClear(t *testing.T) {
	r := newSelRig(t, 20, 6, nil, "keep me")
	_ = r.m.Registry.Register(Command{Name: "cp", Usage: "cp", Run: func(ctx *Ctx, inv Invocation) error {
		ctx.Copy("from a command")
		return nil
	}})
	r.m.Editor.SetValue("/cp")
	r.m.Update(Key{Code: KeyEnter})
	if text, ok := r.m.TakeCopy(); !ok || text != "from a command" {
		t.Fatalf("TakeCopy = %q, %v", text, ok)
	}
	x, y := r.at("keep", 0)
	r.drag(x, y, x+6, y)
	r.wantSelection("keep me")
	r.m.Editor.SetValue("/clear")
	r.m.Update(Key{Code: KeyEnter})
	if r.m.HasSelection() {
		t.Fatal("clear kept the selection")
	}
}

func TestSelectionBlankIsNotCopied(t *testing.T) {
	r := newSelRig(t, 20, 6, nil, "a          b")
	x, y := r.at("a", 0)
	r.drag(x+2, y, x+6, y)
	if text, ok := r.m.Selection(); ok {
		t.Fatalf("blank selection = %q", text)
	}
	if _, ok := r.m.TakeCopy(); ok {
		t.Fatal("blank selection copied")
	}
}

// marked is the text of s.Log drawn in RoleSelection, line by line.
func marked(s Screen) []string {
	var out []string
	for _, l := range s.Log {
		var b strings.Builder
		for _, sp := range l {
			if sp.Role == RoleSelection {
				b.WriteString(sp.Text)
			}
		}
		if b.Len() > 0 {
			out = append(out, b.String())
		}
	}
	return out
}

// A selection on a writer's unterminated line stays on its characters while
// other lines arrive before its newline, and after it.
func TestSelectionStreamingLineStable(t *testing.T) {
	r := newSelRig(t, 40, 10, nil, "done")
	w := r.m.Log.Writer(KindOutput)
	fmt.Fprint(w, "streaming text")
	x0, y0 := r.at("text", 0)
	r.drag(x0, y0, x0+3, y0)
	r.wantSelection("text")
	check := func(when string) {
		t.Helper()
		if got, ok := r.m.Selection(); !ok || got != "text" {
			t.Fatalf("%s: Selection() = %q, %v", when, got, ok)
		}
		if got := marked(r.m.Screen()); len(got) != 1 || got[0] != "text" {
			t.Fatalf("%s: marked %q", when, got)
		}
	}
	r.m.Log.Add(KindInfo, "a note arrives")
	check("after an Add")
	fmt.Fprint(w, " grows")
	check("after more stream text")
	other := r.m.Log.Writer(KindError)
	fmt.Fprint(other, "second writer")
	check("after a second writer begins")
	fmt.Fprint(w, "\n")
	check("after the newline")
	fmt.Fprint(other, " ends\n")
	r.m.Log.Add(KindInfo, "later")
	check("after the second writer's newline")
	// A selection across the two writers' lines keeps both ends.
	x0, y0 = r.at("grows", 0)
	x1, y1 := r.at("second", 0)
	r.drag(x0, y0, x1+5, y1)
	r.wantSelection("grows\nsecond")
}

// Two writers streaming at once: a selection on the newer line does not
// move to the older one when the older one's newline lands.
func TestSelectionTwoWriters(t *testing.T) {
	r := newSelRig(t, 40, 10, nil, "head")
	a, b := r.m.Log.Writer(KindOutput), r.m.Log.Writer(KindOutput)
	fmt.Fprint(a, "alpha stream")
	fmt.Fprint(b, "bravo stream")
	x, y := r.at("bravo", 0)
	r.drag(x, y, x+4, y)
	r.wantSelection("bravo")
	fmt.Fprint(a, " done\n")
	r.wantSelection("bravo")
	fmt.Fprint(b, " done\n")
	r.wantSelection("bravo")
	if got := marked(r.m.Screen()); len(got) != 1 || got[0] != "bravo" {
		t.Fatalf("marked %q", got)
	}
}

// A selection whose lines are all evicted or cleared ends, so esc goes on
// to its usual use.
func TestSelectionGoneEnds(t *testing.T) {
	m, _ := New(Options{LogMax: 2})
	r := &selRig{t: t, m: m, w: 20, h: 6, now: t0}
	m.Log.Add(KindOutput, "old line")
	x, y := r.at("old", 0)
	r.drag(x, y, x+2, y)
	if !m.HasSelection() || !m.Busy() {
		t.Fatal("no selection")
	}
	m.Log.Add(KindOutput, "b")
	m.Log.Add(KindOutput, "c")
	if m.HasSelection() || m.Busy() {
		t.Fatal("an evicted selection lives on")
	}
	fresh, _ := New(Options{})
	if m.Update(Key{Code: KeyEsc}) != fresh.Update(Key{Code: KeyEsc}) {
		t.Error("esc does not do what it does without a selection")
	}
	x, y = r.at("c", 0)
	r.ev(MousePress, x, y)
	r.ev(MousePress, x, y) // a word
	if !m.HasSelection() {
		t.Fatal("no selection")
	}
	m.Log.Clear()
	if m.HasSelection() {
		t.Error("a cleared selection lives on")
	}
}

// ctrl+c with text selected copies it, and is not left to the host, which
// takes a ctrl+c left to it as quit.
func TestSelectionCtrlCCopies(t *testing.T) {
	r := newSelRig(t, 20, 6, nil, "copy me")
	mType(r.m, "typed")
	x, y := r.at("copy", 0)
	r.drag(x, y, x+3, y)
	r.m.TakeCopy() // the release's own copy
	if !mCtrl(r.m, 'c') {
		t.Fatal("ctrl+c with a selection was left to the host")
	}
	if text, ok := r.m.TakeCopy(); !ok || text != "copy" {
		t.Errorf("copied %q, %v", text, ok)
	}
	if r.m.HasSelection() || r.m.Editor.Value() != "typed" {
		t.Errorf("selection %v, line %q: want it cleared and the line kept", r.m.HasSelection(), r.m.Editor.Value())
	}
	// With the selection gone ctrl+c is itself again: it clears the line,
	// then is the host's.
	if !mCtrl(r.m, 'c') || r.m.Editor.Value() != "" {
		t.Errorf("second ctrl+c left %q", r.m.Editor.Value())
	}
	if mCtrl(r.m, 'c') {
		t.Error("ctrl+c on an empty line was not left to the host")
	}
}
