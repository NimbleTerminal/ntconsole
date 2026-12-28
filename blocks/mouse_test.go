// Copyright (c) 2026 Neomantra Corp.

package blocks

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"nimbleterminal.dev/ntconsole"
)

// pointer sends mouse events to a console, each a while after the last unless
// it says how long.
type pointer struct {
	t   *testing.T
	c   *Console
	now time.Time
	f   *ntconsole.Frame
	s   *ntconsole.Screen // what the program drew; nil for the newest
}

func newPointer(t *testing.T, c *Console) *pointer {
	return &pointer{t: t, c: c, now: time.Unix(1000, 0)}
}

func (p *pointer) after(d time.Duration, a ntconsole.MouseAction, x, y int) bool {
	p.now = p.now.Add(d)
	s := p.s
	if s == nil {
		now := p.c.Screen()
		s = &now
	}
	w, h := p.c.w, p.c.h
	if p.f != nil {
		w, h = w+2, h+2
	}
	return p.c.Mouse(ntconsole.Mouse{Action: a, X: x, Y: y, Time: p.now}, *s, w, h, p.f)
}

func (p *pointer) press(x, y int) bool { return p.after(time.Second, ntconsole.MousePress, x, y) }
func (p *pointer) drag(x, y int) bool  { return p.after(time.Millisecond, ntconsole.MouseDrag, x, y) }
func (p *pointer) release(x, y int) bool {
	return p.after(time.Millisecond, ntconsole.MouseRelease, x, y)
}

func (p *pointer) click(x, y int) {
	p.t.Helper()
	if !p.press(x, y) || !p.release(x, y) {
		p.t.Errorf("a click at %d, %d is not used", x, y)
	}
}

func (p *pointer) dragFrom(x, y, x2, y2 int) {
	p.press(x, y)
	p.drag((x+x2)/2, (y+y2)/2)
	p.drag(x2, y2)
	p.release(x2, y2)
}

// quick presses and releases n times in a row, 150 ms apart.
func (p *pointer) quick(n, x, y int) {
	p.click(x, y)
	for range n - 1 {
		p.after(150*time.Millisecond, ntconsole.MousePress, x, y)
		p.release(x, y)
	}
}

func wantCopy(t *testing.T, c *Console, want string) {
	t.Helper()
	got, ok := c.TakeCopy()
	if got != want || ok != (want != "") {
		t.Errorf("copied %q, %v; want %q", got, ok, want)
	}
}

func wantSelection(t *testing.T, c *Console, want string) {
	t.Helper()
	got, ok := c.Selection()
	if got != want || ok != (want != "") {
		t.Errorf("selected %q, %v; want %q", got, ok, want)
	}
	if want != "" && !c.HasSelection() {
		t.Error("HasSelection is false")
	}
}

// sampleCon shows the sample in 32 cells, the prompt under its six rows.
func sampleCon(t *testing.T, h int) (*Console, []*Block, *pointer) {
	c := newCon(t, 32, h)
	c.Log.Add(ntconsole.KindEcho, "> /build all")
	bs := fillSampleBlocks(c.Feed)
	return c, bs, newPointer(t, c)
}

func TestClickToggles(t *testing.T) {
	c, bs, p := sampleCon(t, 7)
	for _, x := range []int{0, 1, 2, 6, 20, 30, 31} { // marks, title, gap, note
		c.SetOpen(bs[1], true)
		p.click(x, 2)
		if c.IsOpen(bs[1]) {
			t.Errorf("a click on cell %d of the title does not close it", x)
		}
		p.click(x, rowOf(c, "compile maps"))
		if !c.IsOpen(bs[1]) {
			t.Errorf("a click on cell %d of the title does not open it", x)
		}
	}
	p.click(5, rowOf(c, "hall-2.txt"))
	p.click(5, rowOf(c, "/build all"))
	if !c.IsOpen(bs[1]) || c.HasSelection() {
		t.Error("a click on text did something")
	}
	c.SetDetail(Summary)
	p.click(5, rowOf(c, "fetch sprites"))
	if !bs[0].run.open {
		t.Error("a click on a shared row does not open it")
	}
	wantCopy(t, c, "")
}

func TestClickThenOutputThenRelease(t *testing.T) {
	c, bs, p := sampleCon(t, 7)
	p.press(6, 1) // fetch sprites
	c.Log.Add(ntconsole.KindOutput, "one\ntwo")
	p.release(6, 1)
	if !c.IsOpen(bs[0]) || !c.IsOpen(bs[1]) {
		t.Error("the block that was pressed is not the one that opened")
	}
	// The program passes the Screen it drew, though the console has moved on.
	c, bs, p = sampleCon(t, 7)
	s := c.Screen()
	c.Log.Add(ntconsole.KindOutput, "one\ntwo")
	c.Screen()
	p.s = &s
	p.click(6, 1)
	if !c.IsOpen(bs[0]) {
		t.Error("a click acts on another Screen than the one it was given")
	}
}

func TestQuickClicksIgnored(t *testing.T) {
	c := newCon(t, 32, 9)
	bs := steps(c, 20, 3)
	p := newPointer(t, c)
	p.quick(4, 4, 7) // the last title, which moves up as it opens
	if !c.IsOpen(bs[19]) || c.HasSelection() {
		t.Errorf("open %v, selection %v", c.IsOpen(bs[19]), c.HasSelection())
	}
	for i, b := range bs[:19] {
		if c.IsOpen(b) {
			t.Errorf("step %d opened", i)
		}
	}
	p.now = p.now.Add(600 * time.Millisecond)
	p.after(0, ntconsole.MousePress, 4, rowOf(c, "▾ step 19"))
	p.release(4, 4)
	if c.IsOpen(bs[19]) {
		t.Error("a click some time later does nothing")
	}
}

func TestClickMoreBelow(t *testing.T) {
	c := newCon(t, 32, 9)
	bs := steps(c, 20, 3)
	p := newPointer(t, c)
	press(c, "ctrl+home")
	wantFollowing(t, c, false)
	if !p.press(4, 7) { // where the last title is then
		t.Error("a press on the marker is not used")
	}
	p.release(4, 7)
	for range 2 {
		p.after(150*time.Millisecond, ntconsole.MousePress, 4, 7)
		p.release(4, 7)
	}
	wantFollowing(t, c, true)
	if c.IsOpen(bs[19]) {
		t.Error("a second click opened what had moved under the pointer")
	}
}

func TestDragAcrossBlocks(t *testing.T) {
	c, _, p := sampleCon(t, 7)
	const want = "compile maps  2.1 s\nhall-2.txt:14: no way out of the room"
	p.dragFrom(4, 2, 10, 4) // from the title's first letter to past the text's end
	wantSelection(t, c, want)
	wantCopy(t, c, want)
	p.dragFrom(20, 4, 0, 2) // the other way, to the fold mark
	wantCopy(t, c, want)
	if rows(c)[2] != "▾ ✗ compile maps           2.1 s" {
		t.Error("a drag that began on a title toggled it")
	}
	// What is selected is drawn so, the gap between title and note too.
	l := c.Screen().Log[2]
	if last := l[len(l)-1]; last.Role != ntconsole.RoleSelection || last.Text != "compile maps           2.1 s" {
		t.Errorf("the title is drawn %+v", l)
	}
}

func TestCopyLeavesOutMarksAndClosedText(t *testing.T) {
	c, bs, p := sampleCon(t, 7)
	bs[1].lost = 5
	c.SetSize(32, 8, nil)
	p.dragFrom(0, 0, 31, 6)
	wantCopy(t, c, "> /build all\nfetch sprites  0.4 s\ncompile maps  2.1 s\nhall-2.txt:14: no way out of the room\npack sounds  61%")
	// The row that says what is lost can be an end.
	p.dragFrom(5, rowOf(c, "earlier lines"), 5, rowOf(c, "the room"))
	wantCopy(t, c, "hall-2.txt:14: no way out of the")
	// A remote line's mark is text the first time only.
	c.Clear()
	c.SetSize(9, 7, nil)
	c.Log.AddMarked(ntconsole.KindRemote, "⇢ ", "one two three")
	p.dragFrom(0, 3, 8, 5)
	wantCopy(t, c, "⇢ one two three")
}

func TestCopyHasWhatWasCut(t *testing.T) {
	c := newCon(t, 20, 4)
	b := c.Feed.Add(Info{Title: "a long title that is cut", Note: "and a long note"})
	p := newPointer(t, c)
	at := rowOf(c, "a long")
	const all = "a long title that is cut  and a long note"
	p.dragFrom(2, at, 19, at+1)
	wantCopy(t, c, all)
	gap := utf8.RuneCountInString(rows(c)[at][:strings.Index(rows(c)[at], "…  ")]) + 1
	p.dragFrom(2, at, gap, at) // to the gap: all of the title, none of the note
	wantCopy(t, c, "a long title that is cut")
	// The … of the note is its last cell, and stands for the rest of it.
	if row := rows(c)[at]; !strings.HasSuffix(row, "  and a …") {
		t.Fatalf("the note is drawn %q", row)
	}
	p.dragFrom(19, at, 2, at)
	wantCopy(t, c, all)
	p.dragFrom(18, at, 2, at)
	wantCopy(t, c, "a long title that is cut  and a")
	p.dragFrom(19, at, 19, at+1)
	wantCopy(t, c, "long note")
	b.Update(func(i *Info) { i.Note = "" })
	p.dragFrom(2, at, 19, at+1)
	wantCopy(t, c, "a long title that is cut")
	// The … stands for what was cut, and is an end of its own.
	dots := len([]rune(strings.TrimRight(rows(c)[at], " "))) - 1
	p.dragFrom(2, at, dots, at)
	wantCopy(t, c, "a long title that is cut")
	p.dragFrom(2, at, dots-1, at)
	wantCopy(t, c, "a long title that")
	p.dragFrom(dots, at, dots, at+1)
	wantCopy(t, c, " is cut")
	// What the block is about is copied with its title.
	b.Update(func(i *Info) { i.Title, i.About, i.Note = "move", "the big lamp", "61%" })
	p.dragFrom(2, at, 19, at+1)
	wantCopy(t, c, "move · the big lamp  61%")
}

func TestCopyOnRelease(t *testing.T) {
	c, _, p := sampleCon(t, 7)
	c.CopyOnRelease = false
	p.dragFrom(4, 1, 8, 1)
	wantCopy(t, c, "")
	wantSelection(t, c, "fetch")
	if !press(c, "ctrl+c") {
		t.Error("ctrl+c is not used")
	}
	wantCopy(t, c, "fetch")
	if c.HasSelection() {
		t.Error("ctrl+c leaves the selection")
	}
}

func TestEscAndCtrlC(t *testing.T) {
	c := newConOf(t, 32, 9, ntconsole.Options{Slash: true})
	c.Log.Add(ntconsole.KindOutput, "some text")
	p := newPointer(t, c)
	typeText(c, "/")
	at := rowOf(c, "some text")
	p.dragFrom(0, at, 3, at)
	if !c.Busy() {
		t.Error("not busy with a selection")
	}
	press(c, "esc")
	if c.HasSelection() || len(c.Screen().List) == 0 {
		t.Error("esc does not drop the selection first")
	}
	press(c, "esc")
	if c.Busy() {
		t.Error("busy with nothing open")
	}
	c.Editor.Reset()
	if press(c, "ctrl+c") {
		t.Error("ctrl+c with nothing selected is used")
	}
	p.dragFrom(0, rowOf(c, "some text"), 3, rowOf(c, "some text"))
	c.ClearSelection()
	if c.HasSelection() || c.Busy() {
		t.Error("ClearSelection leaves one")
	}
}

func TestDragPastEdgeScrolls(t *testing.T) {
	c := newCon(t, 32, 9)
	steps(c, 30, 0)
	p := newPointer(t, c)
	p.press(5, 3)
	if c.DragPastEdge() {
		t.Error("past the edge before the drag")
	}
	for range 5 {
		p.drag(5, -1)
	}
	if !c.DragPastEdge() {
		t.Error("a drag above the view is not past the edge")
	}
	if got := rows(c)[0]; got != "  step 17" {
		t.Errorf("after five rows up the view begins with %q", got)
	}
	p.release(5, -1)
	if got, _ := c.TakeCopy(); !strings.HasPrefix(got, "step 1") || !strings.HasSuffix(got, "\nstep") || strings.Count(got, "\n") < 5 {
		t.Errorf("copied %q", got)
	}
	if c.DragPastEdge() {
		t.Error("past the edge after the release")
	}
	p.press(5, 3)
	p.drag(5, 8) // on the prompt
	p.drag(5, 8)
	if !c.DragPastEdge() {
		t.Error("a drag below the view is not past the edge")
	}
	p.release(5, 8)
	if p.drag(5, 5) || p.release(5, 5) {
		t.Error("a drag with no press is used")
	}
}

func TestWheel(t *testing.T) {
	c := newCon(t, 32, 9)
	steps(c, 30, 0)
	p := newPointer(t, c)
	if !p.after(0, ntconsole.MouseWheelUp, 3, 3) || rows(c)[0] != "  step 19" {
		t.Errorf("a turn up shows %q first", rows(c)[0])
	}
	p.after(0, ntconsole.MouseWheelDown, 3, 3)
	wantFollowing(t, c, true)
	if p.after(0, ntconsole.MouseWheelUp, 32, 3) || p.after(0, ntconsole.MouseWheelUp, 3, 9) || p.press(-1, 3) {
		t.Error("an event outside the console is used")
	}
}

func TestWordAndLine(t *testing.T) {
	c, _, p := sampleCon(t, 7)
	at := rowOf(c, "hall-2.txt")
	p.quick(2, 6, at)
	wantCopy(t, c, "hall-2.txt:14:")
	p.now = p.now.Add(time.Second)
	p.quick(3, 6, at)
	wantCopy(t, c, "hall-2.txt:14: no way out of the room")
}

// What is still being written by the log's writers cannot be selected yet.
func TestPendingIsNotSelected(t *testing.T) {
	c, _, p := sampleCon(t, 8)
	fmt.Fprint(c.Ctx().Out, "50%")
	p.dragFrom(4, rowOf(c, "pack sounds"), 2, rowOf(c, "50%"))
	wantCopy(t, c, "pack sounds  61%")
	p.quick(2, 1, rowOf(c, "50%"))
	wantSelection(t, c, "")
}

func TestSelectionSurvives(t *testing.T) {
	setup := func(max int) (*Console, *Block, *pointer) {
		c := newConOf(t, 32, 9, ntconsole.Options{LogMax: max})
		b := c.Feed.Add(Info{Title: "a", Open: true})
		addLines(b, 3)
		addLines(c.Feed.Add(Info{Title: "b", Open: true}), 2)
		return c, b, newPointer(t, c)
	}
	// Dropped by the limit, in the middle of a drag.
	c, _, p := setup(7)
	p.press(4, rowOf(c, "a line 1"))
	p.drag(8, rowOf(c, "b line 1"))
	wantSelection(t, c, "line 1\na line 2\nb\nb line 0\nb line")
	c.Feed.Add(Info{Title: "c"})
	c.Feed.Add(Info{Title: "c"})
	wantSelection(t, c, "a line 2\nb\nb line 0\nb line")
	c.Feed.Add(Info{Title: "c"})
	wantSelection(t, c, "b\nb line 0\nb line")
	p.release(8, 0)
	wantCopy(t, c, "b\nb line 0\nb line")
	for range 7 {
		c.Feed.Add(Info{Title: "d"})
	}
	wantSelection(t, c, "")
	if c.HasSelection() || c.Busy() {
		t.Error("a selection of nothing that is left")
	}

	// Its oldest lines, dropped by the limit.
	c, _, p = setup(7)
	c.Clear()
	b := c.Feed.Add(Info{Title: "big", Open: true})
	addLines(b, 6)
	p.dragFrom(2, rowOf(c, "line 1"), 11, rowOf(c, "line 3"))
	addLines(b, 3)
	wantSelection(t, c, "big line 3")
	addLines(b, 3)
	wantSelection(t, c, "")

	// Replaced.
	c, b, p = setup(0)
	p.dragFrom(2, rowOf(c, "a line 1"), 8, rowOf(c, "b line 1"))
	b.Replace(ntconsole.Line{{Text: "other"}}, ntconsole.Line{{Text: "text"}}, ntconsole.Line{{Text: "here"}})
	wantSelection(t, c, "")
	if c.HasSelection() {
		t.Error("a selection whose end was replaced goes on")
	}

	// Cleared.
	c, _, p = setup(0)
	p.dragFrom(2, rowOf(c, "a line 1"), 8, rowOf(c, "b line 1"))
	c.Clear()
	if c.HasSelection() {
		t.Error("a selection outlives Clear")
	}

	// The end is in a block that closes: its title stays selected.
	c, b, p = setup(0)
	c.Log.Add(ntconsole.KindOutput, "after")
	p.dragFrom(2, rowOf(c, "▾ a"), 8, rowOf(c, "a line 1"))
	wantSelection(t, c, "a\na line 0\na line")
	c.SetOpen(b, false)
	wantSelection(t, c, "a")
	c.SetOpen(b, true)
	p.dragFrom(2, rowOf(c, "a line 1"), 8, rowOf(c, "b line 0"))
	c.SetOpen(b, false)
	wantSelection(t, c, "b\nb line")

	// A title that changes: no part of a character is copied.
	c, b, p = setup(0)
	p.dragFrom(2, rowOf(c, "▾ a"), 6, rowOf(c, "a line 0"))
	b.Update(func(i *Info) { i.Title = "漢字" })
	wantSelection(t, c, "漢字\na lin")
	c, b, p = setup(0)
	b.Update(func(i *Info) { i.Title = "abcdef" })
	p.dragFrom(3, rowOf(c, "▾ abc"), 4, rowOf(c, "a line 0"))
	b.Update(func(i *Info) { i.Title = "漢字" })
	if got, _ := c.Selection(); !strings.HasPrefix(got, "漢字\n") {
		t.Errorf("selected %q", got)
	}
}

func TestFramed(t *testing.T) {
	c, bs, p := sampleCon(t, 7)
	p.f = &ntconsole.Frame{Title: "console"}
	c.SetSize(34, 9, p.f)
	p.click(6, 2)
	if !c.IsOpen(bs[0]) {
		t.Error("a click in a frame misses the title")
	}
	p.dragFrom(5, 1+rowOf(c, "compile maps"), 8, 1+rowOf(c, "compile maps"))
	wantCopy(t, c, "comp")
	if !p.press(0, 0) || c.HasSelection() {
		t.Error("a press on the frame does not end the selection")
	}
}

// Over a log without blocks, the mouse does what it does in the plain console.
func TestPlainConsoleAgrees(t *testing.T) {
	const w, h = 24, 8
	c, m := newCon(t, w, h), plainModel(t, w, h)
	log := func(k ntconsole.Kind, s string) {
		c.Log.Add(k, s)
		m.Log.Add(k, s)
	}
	texts := []string{"", "one", "open maps/hall-2.txt now", "日本語 テキスト and more of it", "a  b   c    d     e      f", "word   ", "e\u0301\u0301 🇺🇸 👩‍👩‍👧‍👦 x", strings.Repeat("long", 12)}
	for i := range 12 {
		log(ntconsole.KindOutput, texts[i%len(texts)])
	}
	rng := rand.New(rand.NewPCG(3, 4))
	now := time.Unix(1000, 0)
	x, y := 0, 0
	for i := range 2000 {
		if rng.IntN(3) > 0 { // else where it was, for double clicks
			x, y = rng.IntN(w+4)-2, rng.IntN(h+4)-2
		}
		a := []ntconsole.MouseAction{ntconsole.MousePress, ntconsole.MouseDrag, ntconsole.MouseDrag, ntconsole.MouseRelease, ntconsole.MouseWheelUp, ntconsole.MouseWheelDown, ntconsole.MousePress}[rng.IntN(7)]
		s, ms := c.Screen(), m.Screen()
		if a == ntconsole.MousePress && y == h-2 && !s.Following {
			continue // a click on "more below" is only ours
		}
		now = now.Add(time.Duration(rng.IntN(700)) * time.Millisecond)
		ev := ntconsole.Mouse{Action: a, X: x, Y: y, Time: now}
		used, want := c.Mouse(ev, s, w, h, nil), m.Mouse(ev, ms, w, h, nil)
		if rng.IntN(10) == 0 {
			log(ntconsole.KindOutput, texts[rng.IntN(len(texts))])
		}
		where := fmt.Sprintf("event %d, %+v", i, ev)
		if used != want {
			t.Fatalf("%s: used %v, want %v", where, used, want)
		}
		if got, want := rows(c), rowsOf(m.Screen(), w, h); !slices.Equal(got, want) {
			t.Fatalf("%s:\n%s\nwant:\n%s", where, strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
		gt, gok := c.Selection()
		wt, wok := m.Selection()
		if gt != wt || gok != wok || c.DragPastEdge() != m.DragPastEdge() {
			t.Fatalf("%s: selected %q, %v, want %q, %v", where, gt, gok, wt, wok)
		}
		gt, gok = c.TakeCopy()
		wt, wok = m.TakeCopy()
		if gt != wt || gok != wok {
			t.Fatalf("%s: copied %q, %v, want %q, %v", where, gt, gok, wt, wok)
		}
	}
}

func TestSelectionAllocs(t *testing.T) {
	var got [2]float64
	for i, n := range []int{100, 9800} {
		c := newConOf(t, 100, 30, ntconsole.Options{LogMax: 20000})
		fillLines(c, n, false)
		v := c.begin()
		first, _ := v.first()
		last, _ := v.last()
		c.selectLines(v, first, last)
		c.Feed.mu.Unlock()
		got[i] = frameAllocs(c)
		if text, ok := c.Selection(); !ok || strings.Count(text, "\n") != n+n/100-1 {
			t.Errorf("%d lines: %d selected", n, strings.Count(text, "\n")+1)
		}
	}
	if got[1] > got[0]+2 {
		t.Errorf("a frame with a selection makes %v allocations with 100 lines and %v with 9,800", got[0], got[1])
	}
}

// Only a title's own row opens and closes it: not the blank rows above it, nor
// a line below it that is still being written.
func TestClickBesideTitle(t *testing.T) {
	for _, d := range []Detail{Normal, Summary} {
		c := newCon(t, 32, 12)
		c.SetDetail(d)
		bs := steps(c, 2, 1)
		fmt.Fprint(c.Ctx().Out, "still being written")
		p, want := newPointer(t, c), rows(c)
		for _, y := range []int{0, 3, rowOf(c, "still being")} {
			p.click(4, y)
			if got := rows(c); !slices.Equal(got, want) {
				t.Errorf("%v: a click on row %d made\n%s\nof\n%s", d, y, strings.Join(got, "\n"), strings.Join(want, "\n"))
			}
		}
		y := rowOf(c, "still being")
		for n := 2; n <= 3; n++ {
			p.quick(n, 4, y)
			wantSelection(t, c, "")
			wantCopy(t, c, "")
			p.now = p.now.Add(time.Second)
		}
		p.click(4, y-1) // the title, or the shared row, itself
		if !c.IsOpen(bs[1]) && !bs[1].run.open {
			t.Errorf("%v: a click on row %d opened nothing", d, y-1)
		}
	}
}

// A drag that begins on a title is not a click on it, whatever becomes of what
// it selects.
func TestDragFromTitle(t *testing.T) {
	c := newCon(t, 32, 9)
	a := c.Feed.Add(Info{Title: "first"})
	fmt.Fprintln(a, "text")
	table := c.Feed.Add(Info{Title: "table", Open: true})
	table.Append(ntconsole.Line{{Text: "row one"}}, ntconsole.Line{{Text: "row two"}})
	p := newPointer(t, c)
	p.press(3, rowOf(c, "first"))
	p.drag(4, rowOf(c, "row one"))
	table.Replace(ntconsole.Line{{Text: "row 1"}}, ntconsole.Line{{Text: "row 2"}})
	p.release(4, rowOf(c, "row 1"))
	if c.IsOpen(a) {
		t.Error("the drag opened the block it began on")
	}
}

// Text selected inside a block that then closes is not selected any more, the
// last block's too, and does not come back with the block.
func TestSelectionInClosedBlock(t *testing.T) {
	for name, closeIt := range map[string]func(c *Console, b *Block){
		"SetOpen":   func(c *Console, b *Block) { c.SetOpen(b, false) },
		"SetDetail": func(c *Console, _ *Block) { c.SetDetail(Summary) },
		"Update":    func(_ *Console, b *Block) { b.Update(func(i *Info) { i.Open = false }) },
	} {
		for _, after := range []string{"", "a line after it"} {
			c := newCon(t, 32, 9)
			first := c.Feed.Add(Info{Title: "first"})
			c.Log.Add(ntconsole.KindOutput, "between")
			b := c.Feed.Add(Info{Title: "pack", Open: true})
			addLines(b, 3)
			if after != "" {
				c.Log.Add(ntconsole.KindOutput, after)
			}
			p := newPointer(t, c)
			p.dragFrom(3, rowOf(c, "line 0"), 6, rowOf(c, "line 1"))
			closeIt(c, b)
			if c.HasSelection() || c.Busy() {
				t.Errorf("%s, then %q: selection %v, busy %v", name, after, c.HasSelection(), c.Busy())
			}
			c.SetOpen(b, true)
			wantSelection(t, c, "")

			// From above the block into it, all that still shows is.
			p.now = p.now.Add(time.Second)
			p.dragFrom(2, rowOf(c, "first"), 6, rowOf(c, "line 1"))
			c.SetDetail(Normal)
			c.SetOpen(b, false)
			wantSelection(t, c, "first\nbetween\npack")
			_ = first
		}
	}
}

// A frame without rows is told from another by whether it follows.
func TestMarkerOfFrameWithoutRows(t *testing.T) {
	c := newCon(t, 20, 2)
	addLines(c.Feed.Add(Info{Title: "pack", Open: true}), 5)
	press(c, "pgup")
	s := c.Screen()
	if len(s.Log) != 0 || s.Following {
		t.Fatalf("%d rows, following %v; want only the marker", len(s.Log), s.Following)
	}
	c.Clear()
	c.Screen()
	if _, where := c.hit(s, 20, 2, nil, 3, 0); where != hitMore {
		t.Errorf("the marker drawn is hit as %d, want %d", where, hitMore)
	}
}

// There is nothing to open in a block without text, and no key or click does
// so unseen: it is as its Info says once there is.
func TestNothingToOpen(t *testing.T) {
	for _, open := range []bool{false, true} {
		for name, try := range map[string]func(c *Console){
			"enter": func(c *Console) { press(c, "ctrl+o", "enter", "esc") },
			"right": func(c *Console) { press(c, "ctrl+o", "right", "esc") },
			"left":  func(c *Console) { press(c, "ctrl+o", "left", "esc") },
			"click": func(c *Console) { newPointer(t, c).click(6, rowOf(c, "compile")) },
		} {
			c := newCon(t, 32, 9)
			b := c.Feed.Add(Info{Title: "compile", State: Running, Open: open})
			try(c)
			if c.IsOpen(b) != open {
				t.Errorf("%s: open %v, was %v", name, !open, open)
			}
			addLines(b, 1)
			b.Update(func(i *Info) { i.State, i.Open = Failed, true })
			if !c.IsOpen(b) {
				t.Errorf("%s: the block does not open when it fails", name)
			}
		}
	}
}
