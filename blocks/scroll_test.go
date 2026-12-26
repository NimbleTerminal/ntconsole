// Copyright (c) 2026 Neomantra Corp.

package blocks

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
	"time"

	"nimbleterminal.dev/ntconsole"
)

const moreBelow = "-- more below --"

// addLines gives b n numbered lines.
func addLines(b *Block, n int) {
	for i := range n {
		fmt.Fprintf(b, "%s line %d\n", b.Info().Title, i)
	}
}

// steps adds n closed blocks titled step 0 and so on, each with lines.
func steps(c *Console, n, lines int) []*Block {
	var bs []*Block
	for i := range n {
		b := c.Feed.Add(Info{Title: fmt.Sprint("step ", i)})
		addLines(b, lines)
		bs = append(bs, b)
	}
	return bs
}

// rowOf is the row that contains text, or -1.
func rowOf(c *Console, text string) int {
	return slices.IndexFunc(rows(c), func(r string) bool { return strings.Contains(r, text) })
}

func wantFollowing(t *testing.T, c *Console, want bool) {
	t.Helper()
	if got := c.Screen().Following; got != want {
		t.Errorf("following %v, want %v:\n%s", got, want, strings.Join(rows(c), "\n"))
	}
}

// Over a log without blocks, the scrolling keys do what they do in the plain
// console.
func TestScrollKeys(t *testing.T) {
	for _, size := range [][2]int{{40, 9}, {24, 31}, {11, 5}, {40, 2}, {7, 3}} {
		w, h := size[0], size[1]
		c, m := newCon(t, w, h), plainModel(t, w, h)
		for i := range 30 {
			text := fmt.Sprintf("line %d %s", i, strings.Repeat("word ", i%7))
			if i%5 == 0 {
				text = strings.Repeat(" ", i) + "deep"
			}
			c.Log.Add(ntconsole.KindOutput, text)
			m.Log.Add(ntconsole.KindOutput, text)
		}
		keys := []string{"pgup", "pgup", "shift+up", "shift+down", "pgdown", "ctrl+home", "shift+up", "shift+down", "shift+down", "ctrl+end", "shift+down", "shift+up", "shift+up", "ctrl+home", "pgdown"}
		rng := rand.New(rand.NewPCG(1, 2))
		for range 200 {
			keys = append(keys, keys[rng.IntN(15)])
		}
		for i, k := range keys {
			if !press(c, k) {
				t.Errorf("%s is not used", k)
			}
			m.Update(key(k))
			if got, want := rows(c), rowsOf(m.Screen(), w, h); !slices.Equal(got, want) {
				t.Fatalf("%d×%d after key %d, %s:\n%s\nwant:\n%s", w, h, i, k, strings.Join(got, "\n"), strings.Join(want, "\n"))
			}
		}
	}
}

func plainModel(t *testing.T, w, h int) *ntconsole.Model {
	t.Helper()
	m, err := ntconsole.New(ntconsole.Options{Prompt: "> ", Slash: true})
	if err != nil {
		t.Fatal(err)
	}
	m.SetSize(w, h, nil)
	return m
}

func TestScrollKeyWithMenuOpen(t *testing.T) {
	c, m := newConOf(t, 40, 12, ntconsole.Options{Slash: true}), plainModel(t, 40, 12)
	for i := range 30 {
		c.Log.Add(ntconsole.KindOutput, fmt.Sprint("line ", i))
		m.Log.Add(ntconsole.KindOutput, fmt.Sprint("line ", i))
	}
	for _, k := range []string{"/", "pgup", "shift+up", "esc", "ctrl+r", "pgup", "a"} {
		press(c, k)
		m.Update(key(k))
		if got, want := rows(c), rowsOf(m.Screen(), 40, 12); !slices.Equal(got, want) {
			t.Errorf("after %s:\n%s\nwant:\n%s", k, strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
		if in := c.Model; in.Busy() != m.Busy() {
			t.Errorf("after %s the prompt is busy: %v, want %v", k, in.Busy(), m.Busy())
		}
	}
}

func TestHoldsStill(t *testing.T) {
	c := newCon(t, 40, 9)
	bs := steps(c, 20, 2)
	c.SetOpen(bs[4], true)
	press(c, "ctrl+home", "pgdown")
	want := rows(c)
	if want[7] != moreBelow || want[8] != ">" {
		t.Fatalf("scrolled back:\n%s", strings.Join(want, "\n"))
	}
	for i := range 20 {
		c.Log.Add(ntconsole.KindOutput, fmt.Sprint("new ", i))
		c.Feed.Add(Info{Title: "new"})
	}
	if got := rows(c); !slices.Equal(got, want) {
		t.Errorf("new output moved the view:\n%s\nfrom:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// A line that grows under a view scrolled back to its last row does not take
// the view along.
func TestHoldsStillOnGrowingLine(t *testing.T) {
	c := newCon(t, 20, 6)
	steps(c, 8, 0)
	b := c.Feed.Add(Info{Title: "log", Open: true})
	fmt.Fprint(b, "one two three four five six")
	c.Feed.Add(Info{Title: "last"})
	c.Feed.Add(Info{Title: "very last"})
	press(c, "shift+up")
	want := rows(c)
	fmt.Fprint(b, " seven eight nine ten eleven twelve thirteen")
	if got := rows(c); !slices.Equal(got[:3], want[:3]) {
		t.Errorf("moved to:\n%s\nfrom:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestEnterFollows(t *testing.T) {
	c := newCon(t, 40, 9)
	steps(c, 12, 2)
	press(c, "ctrl+home")
	wantFollowing(t, c, false)
	enter(c, "nonsense")
	wantFollowing(t, c, true)
	if rowOf(c, "> nonsense") < 0 {
		t.Errorf("the line entered is not in view:\n%s", strings.Join(rows(c), "\n"))
	}
	// A line that came from elsewhere does not move the view.
	press(c, "ctrl+home")
	want := rows(c)
	c.Run("nonsense")
	c.Log.Add(ntconsole.KindEcho, "> logged by the program")
	if got := rows(c); !slices.Equal(got, want) {
		t.Errorf("a remote line moved the view:\n%s", strings.Join(got, "\n"))
	}
}

func TestOpenFits(t *testing.T) {
	c := newCon(t, 40, 9)
	bs := steps(c, 12, 3)
	if got := rowOf(c, "step 11"); got != 7 {
		t.Fatalf("the last title is on row %d", got)
	}
	c.SetOpen(bs[11], true)
	if !c.IsOpen(bs[11]) {
		t.Error("not open")
	}
	if got := rowOf(c, "step 11 line 0"); got != 5 || rowOf(c, "step 11 line 2") != 7 {
		t.Errorf("not all of it shows:\n%s", strings.Join(rows(c), "\n"))
	}
	wantFollowing(t, c, true)

	// One in the middle stays where it is, and what is below moves down.
	c.SetOpen(bs[8], true)
	if got := rowOf(c, "step 8"); got != 1 || rowOf(c, "step 8 line 2") != 4 {
		t.Errorf("opened in the middle:\n%s", strings.Join(rows(c), "\n"))
	}
	wantFollowing(t, c, false)

	// One too low for all of its text moves up, just far enough.
	c.SetOpen(bs[8], false)
	c.SetOpen(bs[11], false)
	press(c, "ctrl+home")
	c.SetOpen(bs[6], true) // on the lowest row of 7
	if got := rowOf(c, "step 6"); got != 3 || rowOf(c, "step 6 line 2") != 6 {
		t.Errorf("opened on the lowest row:\n%s", strings.Join(rows(c), "\n"))
	}
}

func TestOpenTaller(t *testing.T) {
	c := newCon(t, 40, 9)
	bs := steps(c, 12, 30)
	for _, i := range []int{11, 9, 3} { // in view twice, and out of it
		c.SetOpen(bs[i], true)
		if got := rowOf(c, fmt.Sprintf("▾ step %d", i)); got != 0 {
			t.Errorf("step %d is on row %d:\n%s", i, got, strings.Join(rows(c), "\n"))
		}
		wantFollowing(t, c, false)
	}
}

// SetOpen shows a block that is out of view, open already or not.
func TestOpenOutOfView(t *testing.T) {
	c := newCon(t, 40, 9)
	bs := steps(c, 40, 2)
	c.SetOpen(bs[3], true)
	if got := rowOf(c, "step 3 line 1"); got != 2 {
		t.Errorf("one above the view:\n%s", strings.Join(rows(c), "\n"))
	}
	c.SetOpen(bs[30], true)
	if got := rowOf(c, "step 30 line 1"); got != 6 {
		t.Errorf("one below the view:\n%s", strings.Join(rows(c), "\n"))
	}
	press(c, "ctrl+end")
	c.SetOpen(bs[3], true)
	if got := rowOf(c, "step 3 line 1"); got != 2 {
		t.Errorf("one that is open:\n%s", strings.Join(rows(c), "\n"))
	}
}

func TestCloseKeepsTitle(t *testing.T) {
	c := newCon(t, 40, 9)
	bs := steps(c, 40, 5)
	c.SetOpen(bs[20], true)
	at := rowOf(c, "▾ step 20")
	c.toggle(place{bs[20].id, lineTitle})
	if got := rowOf(c, "▸ step 20"); got != at || c.IsOpen(bs[20]) {
		t.Errorf("the title went from row %d to %d", at, got)
	}
	c.toggle(place{bs[20].id, lineTitle})
	if got := rowOf(c, "▾ step 20"); got != at || !c.IsOpen(bs[20]) {
		t.Errorf("opened again, the title went from row %d to %d", at, got)
	}
	// From a view that begins inside the block.
	addLines(bs[20], 40)
	c.SetOpen(bs[20], true)
	press(c, "pgdown")
	if got := rowOf(c, "step 20 line 1"); got != 0 {
		t.Fatalf("the view does not begin inside the block:\n%s", strings.Join(rows(c), "\n"))
	}
	c.SetOpen(bs[20], false)
	if got := rowOf(c, "▸ step 20"); got != 0 {
		t.Errorf("closed from inside, its title is on row %d:\n%s", got, strings.Join(rows(c), "\n"))
	}
	// Closing a block that is not in view does not move the view.
	c.SetOpen(bs[2], true)
	c.SetOpen(bs[35], true)
	c.SetOpen(bs[20], true)
	want := rows(c)
	c.SetOpen(bs[2], false)
	c.SetOpen(bs[35], false)
	if got := rows(c); !slices.Equal(got, want) {
		t.Errorf("closing others moved the view:\n%s\nfrom:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	press(c, "ctrl+end")
	c.SetOpen(bs[20], false)
	wantFollowing(t, c, true)
}

func TestCloseLeavesNoBlankRows(t *testing.T) {
	c := newCon(t, 40, 9)
	bs := steps(c, 10, 30)
	c.SetOpen(bs[9], true)
	c.SetOpen(bs[9], false)
	if got := rowOf(c, "▸ step 9"); got != 7 {
		t.Errorf("the last title is on row %d:\n%s", got, strings.Join(rows(c), "\n"))
	}
	wantFollowing(t, c, true)
}

func TestSetOpenFromCommand(t *testing.T) {
	c := newConOf(t, 40, 12, ntconsole.Options{Slash: true})
	bs := steps(c, 20, 6)
	command(t, c, "show", func(*ntconsole.Ctx) error {
		c.SetOpen(bs[4], true)
		return nil
	})
	press(c, "ctrl+home")
	within(t, 2*time.Second, "a command that opens a block", func() { enter(c, "/show") })
	if !c.IsOpen(bs[4]) || rowOf(c, "▾ step 4") != 0 || rowOf(c, "step 4 line 5") != 6 {
		t.Errorf("opened by a command:\n%s", strings.Join(rows(c), "\n"))
	}
	// In Summary the row it is under opens too.
	c.SetDetail(Summary)
	enter(c, "/show")
	if !c.IsOpen(bs[4]) || rowOf(c, "step 4 line 5") < 0 {
		t.Errorf("opened by a command, in Summary:\n%s", strings.Join(rows(c), "\n"))
	}
	press(c, "ctrl+home")
	if got := rows(c)[0]; !strings.HasPrefix(got, "▾ step 0, step 1") {
		t.Errorf("the shared row is %q", got)
	}
}

// A block opened by hand does not vanish when a neighbor joins it on a shared
// row, and one closed again does not open the row.
func TestSharedRowKeepsOpened(t *testing.T) {
	for _, open := range []bool{true, false} {
		c := newCon(t, 40, 9)
		c.SetDetail(Summary)
		b := c.Feed.Add(Info{Title: "a"})
		addLines(b, 1)
		c.SetOpen(b, true)
		c.SetOpen(b, open)
		c.Feed.Add(Info{Title: "b"})
		if got := c.IsOpen(b); got != open {
			t.Errorf("opened by hand %v, then a neighbor: open %v", open, got)
		}
		if got := rowOf(c, "a line 0") >= 0; got != open {
			t.Errorf("opened by hand %v, then a neighbor: its text shows %v", open, got)
		}
	}
}

func TestToggleSharedRow(t *testing.T) {
	c := newCon(t, 40, 9)
	bs := steps(c, 3, 2)
	c.SetDetail(Summary)
	p := place{bs[0].id, lineShared}
	c.toggle(p)
	wantRows(t, c, "\n\n\n\n▾ step 0, step 1, step 2\n▸ step 0\n▸ step 1\n▸ step 2\n>")
	c.toggle(p)
	wantRows(t, c, "\n\n\n\n\n\n\n▸ step 0, step 1, step 2\n>")
	c.toggle(place{bs[1].id, lineTitle}) // not shown: nothing to toggle
	if bs[1].hand != 0 {
		t.Error("a title that is not shown was toggled")
	}
}

// SetOpen does nothing for a plain block, and for one that is not in the feed.
func TestSetOpenElsewhere(t *testing.T) {
	c := newCon(t, 40, 9)
	plain := c.Feed.Add(Info{})
	c.SetOpen(plain, false)
	if !c.IsOpen(plain) {
		t.Error("a plain block was closed")
	}
	c.SetOpen(nil, true)
	c.SetOpen(newCon(t, 9, 9).Feed.Add(Info{Title: "x"}), true)
	gone := c.Feed.Add(Info{Title: "x"})
	c.Clear()
	c.SetOpen(gone, true)
	if c.IsOpen(gone) {
		t.Error("a block that is gone was opened")
	}
	c = newCon(t, 0, 0) // before the size is known
	b := c.Feed.Add(Info{Title: "x"})
	c.SetOpen(b, true)
	if !c.IsOpen(b) {
		t.Error("not opened before SetSize")
	}
}

func TestBackgroundOpenDoesNotScroll(t *testing.T) {
	c := newCon(t, 40, 9)
	bs := steps(c, 30, 4)
	press(c, "pgup")
	want := rows(c)
	for _, i := range []int{2, 29} {
		bs[i].Update(func(i *Info) { i.Open, i.State = true, None })
	}
	if got := rows(c); !slices.Equal(got, want) {
		t.Errorf("moved to:\n%s\nfrom:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestResizeKeepsText(t *testing.T) {
	c := newCon(t, 40, 9)
	steps(c, 10, 0)
	b := c.Feed.Add(Info{Title: "story", Open: true})
	for i := range 80 {
		fmt.Fprintf(b, "word%02d ", i)
	}
	press(c, "shift+up", "shift+up", "shift+up")
	word, _, _ := strings.Cut(strings.TrimSpace(rows(c)[6]), " ") // the lowest row above the marker
	if !strings.HasPrefix(word, "word") {
		t.Fatalf("not in the text:\n%s", strings.Join(rows(c), "\n"))
	}
	for _, w := range []int{25, 60, 13, 40} {
		c.SetSize(w, 9, nil)
		if rowOf(c, word) < 0 {
			t.Errorf("at %d cells %s went out of view:\n%s", w, word, strings.Join(rows(c), "\n"))
		}
	}
	// Two changes with no frame between them.
	c.SetSize(12, 9, nil)
	c.SetSize(50, 9, nil)
	if rowOf(c, word) < 0 {
		t.Errorf("after two changes %s went out of view:\n%s", word, strings.Join(rows(c), "\n"))
	}
}

func TestDetailKeepsPlace(t *testing.T) {
	c := newCon(t, 40, 9)
	for i := range 12 {
		c.Log.Add(ntconsole.KindEcho, fmt.Sprint("> build ", i))
		for j := range 3 {
			b := c.Feed.Add(Info{Title: fmt.Sprintf("step %d.%d", i, j), Open: true})
			addLines(b, 3)
		}
	}
	for rowOf(c, "step 6.1 line 1") != 6 {
		press(c, "shift+up")
	}
	c.SetDetail(Summary)
	if got := rowOf(c, "▸ step 6.0, step 6.1"); got != 6 {
		t.Errorf("its shared row is on row %d:\n%s", got, strings.Join(rows(c), "\n"))
	}
}

func TestDropWhileScrolledBack(t *testing.T) {
	c := newConOf(t, 40, 9, ntconsole.Options{LogMax: 40})
	steps(c, 40, 0)
	press(c, "ctrl+home")
	for i := range 20 {
		c.Feed.Add(Info{Title: fmt.Sprint("new ", i)})
	}
	got := rows(c)
	if !strings.Contains(got[0], "step 20") || !strings.Contains(got[6], "step 26") || got[7] != moreBelow {
		t.Errorf("the oldest page left is not shown:\n%s", strings.Join(got, "\n"))
	}
	// Cleared, the view follows what comes next.
	c.Clear()
	steps(c, 20, 0)
	wantFollowing(t, c, true)
}

// A block that grows or opens in a scrolled view pushes what is under it down,
// and nothing above it moves.
func TestGrowingInViewHoldsStill(t *testing.T) {
	open := func(i *Info) { i.State, i.Open = Failed, true }
	for _, tt := range []struct {
		name  string
		start func(t *testing.T, c *Console) (grow func())
		still int    // the rows from the top that stay
		then  string // the row after them
	}{
		{"writes on", func(_ *testing.T, c *Console) func() {
			b := c.Feed.Add(Info{Title: "compile", State: Running, Open: true})
			addLines(b, 4)
			steps(c, 6, 0)
			press(c, "ctrl+home")
			return func() { addLines(b, 4) }
		}, 5, "  compile line 0"},
		{"writes on, one row at a time", func(_ *testing.T, c *Console) func() {
			steps(c, 2, 0)
			b := c.Feed.Add(Info{Title: "compile", State: Running, Open: true})
			steps(c, 9, 0)
			press(c, "ctrl+home", "shift+down")
			return func() {
				for range 20 {
					addLines(b, 1)
					c.Screen()
				}
			}
		}, 1, "▾ … compile"},
		{"opened by its Info", func(_ *testing.T, c *Console) func() {
			bs := steps(c, 14, 4)
			press(c, "ctrl+home")
			return func() { bs[3].Update(open) }
		}, 3, "▾ ✗ step 3"},
		{"writes on after a click", func(t *testing.T, c *Console) func() {
			bs := steps(c, 7, 2)
			newPointer(t, c).click(6, rowOf(c, "step 3"))
			return func() { addLines(bs[3], 6) }
		}, 6, "  step 3 line 0"},
		{"opened while browsing", func(_ *testing.T, c *Console) func() {
			bs := steps(c, 12, 4)
			press(c, "ctrl+o", "up", "up", "up", "up", "up", "up") // up to step 5; from step 4 on is in view
			return func() { bs[6].Update(open) }
		}, 2, "▾ ✗ step 6"},
	} {
		c := newCon(t, 32, 9)
		grow := tt.start(t, c)
		was := rows(c)
		grow()
		got := rows(c)
		if !slices.Equal(got[:tt.still], was[:tt.still]) || got[tt.still] != tt.then || got[7] != moreBelow {
			t.Errorf("%s:\n%s\nfrom:\n%s", tt.name, strings.Join(got, "\n"), strings.Join(was, "\n"))
		}
	}
}

// A view scrolled back into a line that is still being written stays there, as
// in the plain console, also when the line ends.
func TestUnfinishedLineHoldsStill(t *testing.T) {
	const w, h = 20, 8
	c, m := newCon(t, w, h), plainModel(t, w, h)
	rng := rand.New(rand.NewPCG(5, 6))
	unfinished, seen := false, 0
	for i := range 4000 {
		what := ""
		switch n := rng.IntN(12); {
		case n < 3:
			what = strings.Repeat("some words here ", rng.IntN(7))
			unfinished = unfinished || what != ""
			if n == 0 && unfinished {
				what += "end\n"
				unfinished = false
			}
			fmt.Fprint(c.Ctx().Out, what)
			fmt.Fprint(m.Ctx().Out, what)
		case n == 3 && !unfinished: // or it would go above that line
			what = fmt.Sprint("line ", i)
			c.Log.Add(ntconsole.KindOutput, what)
			m.Log.Add(ntconsole.KindOutput, what)
		case n > 4:
			what = []string{"shift+up", "shift+up", "shift+up", "shift+down", "pgup", "pgdown", "ctrl+end"}[n-5]
			press(c, what)
			m.Update(key(what))
		}
		if unfinished && !m.Screen().Following {
			seen++
		}
		if got, want := rows(c), rowsOf(m.Screen(), w, h); !slices.Equal(got, want) {
			t.Fatalf("step %d, %q:\n%s\nwant:\n%s", i, what, strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
	}
	if seen < 200 {
		t.Errorf("only %d steps were scrolled back over an unfinished line", seen)
	}
}

// The other unfinished lines are known apart when one of them ends.
func TestUnfinishedLinesHoldStill(t *testing.T) {
	c := newCon(t, 20, 8)
	addLines(c.Feed.Add(Info{Title: "pack", Open: true}), 9)
	a, b := c.Log.Writer(ntconsole.KindOutput), c.Log.Writer(ntconsole.KindOutput)
	fmt.Fprint(a, "short")
	fmt.Fprint(b, strings.Repeat("some words here ", 12))
	press(c, "shift+up", "shift+up")
	want := rows(c)
	if !strings.Contains(want[0], "words here") {
		t.Fatalf("the view does not begin in the long line:\n%s", strings.Join(want, "\n"))
	}
	for _, end := range []func(){
		func() { fmt.Fprintln(a) },
		func() { c.Feed.Add(Info{Title: "sounds"}) },
		func() { fmt.Fprintln(b) },
		func() { steps(c, 5, 0) },
	} {
		end()
		if got := rows(c); !slices.Equal(got, want) {
			t.Fatalf("moved to:\n%s\nfrom:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
	}
}

// A table that is redrawn, however often between two frames, stays where it is
// scrolled to.
func TestRedrawnTableHoldsStill(t *testing.T) {
	for n := range 4 {
		c := newCon(t, 32, 9)
		b := c.Feed.Add(Info{Title: "table", Open: true})
		draw := func(k int) {
			var ls []ntconsole.Line
			for i := range 40 {
				ls = append(ls, ntconsole.Line{{Text: fmt.Sprintf("row %d is %d", i, k)}})
			}
			b.Replace(ls...)
		}
		want := func(first, last int) {
			t.Helper()
			got := rows(c)
			if got[0] != fmt.Sprintf("  row %d is %d", first, n) || got[len(got)-3] != fmt.Sprintf("  row %d is %d", last, n) {
				t.Errorf("replaced %d times, want rows %d to %d:\n%s", n, first, last, strings.Join(got, "\n"))
			}
		}
		again := func() {
			for range n {
				draw(-1)
			}
			draw(n)
		}
		draw(0)
		press(c, "pgup", "pgup")
		again()
		want(18, 24)
		again()
		c.SetSize(32, 7, nil) // the lowest row stays
		want(20, 24)
		press(c, "ctrl+o") // to the title, and back
		again()
		press(c, "esc")
		want(20, 24)
	}
}

// Clearing the log takes the unfinished line in view away. Another that begins
// is not taken for it.
func TestUnfinishedLineCleared(t *testing.T) {
	c := newCon(t, 20, 8)
	steps(c, 12, 0)
	fmt.Fprint(c.Log.Writer(ntconsole.KindOutput), strings.Repeat("some words here ", 20))
	press(c, "shift+up", "shift+up", "shift+up")
	wantFollowing(t, c, false)
	c.Log.Clear()
	fmt.Fprint(c.Log.Writer(ntconsole.KindOutput), strings.Repeat("another line now ", 20))
	wantFollowing(t, c, true)
}
