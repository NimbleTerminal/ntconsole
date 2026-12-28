// Copyright (c) 2026 Neomantra Corp.

package blocks

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"

	"nimbleterminal.dev/ntconsole"
)

const (
	hintClosed = "↑↓ move · → open · ctrl+c copy · esc back"
	hintOpen   = "↑↓ move · → lines · ← close · ctrl+c copy · esc back"
	hintPlain  = "↑↓ move · → lines · ctrl+c copy · esc back"
	hintEmpty  = "↑↓ move · ctrl+c copy · esc back"
	hintLine   = "↑↓ line · shift+↑↓ select · ctrl+c copy · ← back"
)

// marked is what is drawn as selected, its rows joined with "|" and its gaps
// one space wide.
func marked(c *Console) string {
	var out []string
	for _, l := range c.Screen().Log {
		text, any := "", false
		for _, sp := range l {
			if sp.Role == ntconsole.RoleSelection {
				text, any = text+sp.Text, true
			}
		}
		if any {
			out = append(out, strings.Join(strings.Fields(text), " "))
		}
	}
	return strings.Join(out, "|")
}

func wantMarked(t *testing.T, c *Console, want string) {
	t.Helper()
	if got := marked(c); got != want {
		t.Errorf("marked %q, want %q in:\n%s", got, want, strings.Join(rows(c), "\n"))
	}
}

func wantHint(t *testing.T, c *Console, full string) {
	t.Helper()
	want := full
	for ansi.StringWidth(want) > c.w-1 {
		want = want[:strings.LastIndex(want, " · ")]
	}
	if got := rows(c)[c.h-1]; got != want {
		t.Errorf("the prompt's row is %q, want %q", got, want)
	}
}

// atPrompt checks that nothing is marked and the prompt has line.
func atPrompt(t *testing.T, c *Console, line string) {
	t.Helper()
	wantMarked(t, c, "")
	if got := rows(c)[c.h-1]; got != strings.TrimRight("> "+line, " ") {
		t.Errorf("the prompt's row is %q, want the line %q", got, line)
	}
	if _, ok := c.Marked(); ok {
		t.Error("a block is still marked")
	}
}

// atSizes runs a test in a small panel and in a large one, with the sample.
func atSizes(t *testing.T, fn func(t *testing.T, c *Console, bs []*Block)) {
	for _, size := range [][2]int{{40, 8}, {100, 30}} {
		t.Run(fmt.Sprintf("%dx%d", size[0], size[1]), func(t *testing.T) {
			c := newConOf(t, size[0], size[1], ntconsole.Options{Slash: true})
			c.Log.Add(ntconsole.KindEcho, "> /build all")
			fn(t, c, fillSampleBlocks(c.Feed))
		})
	}
}

func TestBrowseKeys(t *testing.T) {
	atSizes(t, func(t *testing.T, c *Console, bs []*Block) {
		for _, k := range []string{"alt+up", "ctrl+o"} {
			typeText(c, "half")
			if !press(c, k) {
				t.Errorf("%s is not used", k)
			}
			wantMarked(t, c, "pack sounds 61%")
			wantHint(t, c, hintClosed)
			if b, ok := c.Marked(); b != bs[2] || !ok {
				t.Error("Marked is not the block")
			}
			if !c.Busy() {
				t.Error("not busy while browsing")
			}
			press(c, "esc")
			atPrompt(t, c, "half")
			c.Editor.Reset()
		}

		// up, down
		press(c, "ctrl+o", "up")
		wantMarked(t, c, "compile maps 2.1 s")
		wantHint(t, c, hintOpen)
		press(c, "alt+up") // held down, it goes on up
		wantMarked(t, c, "fetch sprites 0.4 s")
		press(c, "up")
		wantMarked(t, c, "> /build all")
		wantHint(t, c, hintPlain)
		press(c, "up")
		wantMarked(t, c, "> /build all")
		press(c, "down", "down", "down")
		wantMarked(t, c, "pack sounds 61%")
		press(c, "down")
		atPrompt(t, c, "")

		// enter
		press(c, "ctrl+o", "enter")
		if !c.IsOpen(bs[2]) {
			t.Error("enter does not open")
		}
		wantMarked(t, c, "pack sounds 61%")
		press(c, "enter")
		if c.IsOpen(bs[2]) {
			t.Error("enter does not close")
		}

		// right, left
		press(c, "right")
		if !c.IsOpen(bs[2]) {
			t.Error("right does not open")
		}
		wantMarked(t, c, "pack sounds 61%")
		press(c, "right")
		wantMarked(t, c, "hidden")
		wantHint(t, c, hintLine)
		press(c, "left")
		wantMarked(t, c, "pack sounds 61%")
		press(c, "left")
		if c.IsOpen(bs[2]) {
			t.Error("left does not close")
		}
		press(c, "left")
		wantMarked(t, c, "pack sounds 61%")

		// up, down in the lines
		fmt.Fprint(bs[1], strings.Repeat("long ", 30)+"\nlast\n")
		press(c, "up", "right")
		wantMarked(t, c, "hall-2.txt:14: no way out of the room")
		press(c, "up")
		wantMarked(t, c, "hall-2.txt:14: no way out of the room")
		press(c, "down")
		if got := strings.ReplaceAll(marked(c), "|", " "); got != strings.TrimSpace(strings.Repeat("long ", 30)) {
			t.Errorf("a line that wraps is marked %q", got)
		}
		press(c, "down", "down")
		wantMarked(t, c, "last")
		press(c, "enter") // closes the block it is in
		wantMarked(t, c, "compile maps 2.1 s")
		if c.IsOpen(bs[1]) {
			t.Error("enter on a line does not close its block")
		}

		// A plain block's lines, and enter, which has nothing to close.
		press(c, "up", "up", "enter", "right")
		wantMarked(t, c, "> /build all")
		wantHint(t, c, hintLine)
		press(c, "enter", "left")
		wantHint(t, c, hintPlain)
		press(c, "left")
		wantHint(t, c, hintPlain)
	})
}

func TestBrowseCopies(t *testing.T) {
	atSizes(t, func(t *testing.T, c *Console, bs []*Block) {
		fmt.Fprint(bs[2], "more  \n\nend")
		press(c, "ctrl+o", "ctrl+c")
		wantCopy(t, c, "hidden\nmore\n\nend") // closed
		atPrompt(t, c, "")
		press(c, "ctrl+o", "up", "right", "ctrl+c")
		wantCopy(t, c, "hall-2.txt:14: no way out of the room")
		atPrompt(t, c, "")
		c.Feed.Add(Info{Title: "no text", About: "at all", Note: "yet"})
		press(c, "ctrl+o")
		wantHint(t, c, hintEmpty)
		press(c, "right", "ctrl+c")
		wantCopy(t, c, "no text · at all  yet")
		press(c, "ctrl+t", "ctrl+t") // Summary
		press(c, "ctrl+o", "ctrl+c")
		wantCopy(t, c, "fetch sprites, compile maps, pack sounds, no text  1 failed")
		atPrompt(t, c, "")
	})
}

func TestBrowseScrollsAndDetail(t *testing.T) {
	atSizes(t, func(t *testing.T, c *Console, bs []*Block) {
		steps(c, 60, 1)
		typeText(c, "/")
		press(c, "ctrl+o", "pgup")
		wantFollowing(t, c, false)
		wantMarked(t, c, "") // scrolled out of view
		if b, ok := c.Marked(); !ok || b.Info().Title != "step 59" {
			t.Error("scrolling moved the mark")
		}
		press(c, "ctrl+home")
		if got := rows(c)[0]; got != "> /build all" {
			t.Errorf("ctrl+home shows %q first", got)
		}
		press(c, "ctrl+end")
		wantFollowing(t, c, true)
		wantMarked(t, c, "step 59")
		press(c, "ctrl+t") // Verbose
		if c.Detail() != Verbose {
			t.Error("ctrl+t does not change the detail")
		}
		wantMarked(t, c, "step 59")
		press(c, "pgup", "pgup", "up")
		wantMarked(t, c, "step 58") // back in view
		press(c, "esc")
		if len(c.Screen().List) == 0 {
			t.Error("scrolling closed the menu that was open before")
		}
	})
}

func TestBrowseReserved(t *testing.T) {
	c := newConOf(t, 40, 8, ntconsole.Options{Reserved: ntconsole.Actions{{ID: "restore", Keys: []string{"f2", "ctrl+r"}}}})
	b := c.Feed.Add(Info{Title: "a"})
	press(c, "ctrl+o")
	if press(c, "ctrl+r") {
		t.Error("a reserved key is used")
	}
	if got, ok := c.Marked(); got != b || !ok {
		t.Error("a reserved key ends browsing")
	}
}

func TestBrowseStartsAtNewestInView(t *testing.T) {
	c := newCon(t, 40, 8)
	bs := steps(c, 40, 3)
	press(c, "ctrl+home", "pgdown")
	want := rows(c)
	if !c.Browse() {
		t.Fatal("Browse is false")
	}
	wantMarked(t, c, "step 11")
	if got := rows(c); !slices.Equal(got[:7], want[:7]) {
		t.Error("starting to browse moved the view")
	}
	press(c, "esc", "ctrl+end")
	// Below the block's title, in its text: the title comes into view.
	addLines(bs[39], 30)
	c.SetOpen(bs[39], true)
	press(c, "ctrl+end")
	wantMarked(t, c, "")
	c.Browse()
	wantMarked(t, c, "step 39")
	if rowOf(c, "▾ step 39") != 0 {
		t.Errorf("the title is not on the top row:\n%s", strings.Join(rows(c), "\n"))
	}
	press(c, "esc", "ctrl+end")
	// Plain text taller than the view stays where it is.
	for i := range 30 {
		c.Log.Add(ntconsole.KindOutput, fmt.Sprint("out ", i))
	}
	want = rows(c)
	c.Browse()
	wantFollowing(t, c, true)
	wantMarked(t, c, "out 23|out 24|out 25|out 26|out 27|out 28|out 29")
	press(c, "right") // the first of its lines in view
	wantMarked(t, c, "out 23")
	if got := rows(c); !slices.Equal(got[:7], want[:7]) {
		t.Error("going into the lines moved the view")
	}
	press(c, "up")
	wantMarked(t, c, "out 22")
	press(c, "esc", "esc")
	// A line that is not finished is not a block.
	fmt.Fprint(c.Ctx().Out, "50%")
	press(c, "ctrl+end", "ctrl+o", "right")
	wantMarked(t, c, "out 24")
}

func TestBrowseNothing(t *testing.T) {
	c := newCon(t, 40, 8)
	fmt.Fprint(c.Ctx().Out, "50%")
	if c.Browse() || !press(c, "ctrl+o") || !press(c, "alt+up") || c.Busy() {
		t.Error("browsing with no blocks")
	}
	c = newCon(t, 0, 0)
	c.Feed.Add(Info{Title: "a"})
	if c.Browse() || c.Busy() {
		t.Error("browsing before SetSize")
	}
}

func TestTypingLeaves(t *testing.T) {
	atSizes(t, func(t *testing.T, c *Console, bs []*Block) {
		typeText(c, "ab")
		press(c, "ctrl+o", "x")
		if got := rows(c)[c.h-1]; got != "> abx" {
			t.Errorf("the prompt's row is %q", got)
		}
		wantMarked(t, c, "pack sounds 61%") // still, for a command to use
		press(c, "ctrl+o")
		c.Update(ntconsole.Key{Paste: true, Text: "yz"})
		if got := rows(c)[c.h-1]; got != "> abxyz" {
			t.Errorf("after a paste the prompt's row is %q", got)
		}
		press(c, "ctrl+o", "up", "right", "backspace")
		if got := rows(c)[c.h-1]; got != "> abxy" {
			t.Errorf("after backspace the prompt's row is %q", got)
		}
		wantMarked(t, c, "compile maps 2.1 s") // the block, not the line
	})
}

func TestMenuHiddenWhileBrowsing(t *testing.T) {
	c := newConOf(t, 40, 12, ntconsole.Options{Slash: true})
	steps(c, 30, 0)
	typeText(c, "/")
	open := c.Screen()
	if len(open.List) == 0 {
		t.Fatal("no menu")
	}
	press(c, "alt+up", "up")
	s := c.Screen()
	if s.List != nil || s.ListTitle != nil {
		t.Error("the menu shows while browsing")
	}
	if len(s.Log) != 11 {
		t.Errorf("%d rows of blocks, want 11", len(s.Log))
	}
	press(c, "esc")
	if s := c.Screen(); len(s.List) != len(open.List) || s.Prompt.Text() != open.Prompt.Text() {
		t.Error("the menu is not back")
	}
	press(c, "esc")
	c.Editor.Reset()
	enter(c, "/nothing")
	press(c, "ctrl+r", "n")
	was := rows(c)[11]
	press(c, "ctrl+o")
	wantHint(t, c, hintPlain)
	press(c, "esc")
	if got := rows(c)[11]; got != was || !strings.HasPrefix(got, "(search)") {
		t.Errorf("the search is not back: %q", got)
	}
}

func TestSelectLinesAcrossBlocks(t *testing.T) {
	atSizes(t, func(t *testing.T, c *Console, bs []*Block) {
		press(c, "ctrl+o", "up", "shift+down", "shift+down")
		wantMarked(t, c, "compile maps 2.1 s|hall-2.txt:14: no way out of the room|pack sounds 61%")
		press(c, "shift+down") // there is no more
		press(c, "ctrl+c")
		wantCopy(t, c, "compile maps  2.1 s\nhall-2.txt:14: no way out of the room\npack sounds  61%")
		atPrompt(t, c, "")

		press(c, "ctrl+o", "shift+up", "shift+up", "shift+down", "ctrl+c")
		wantCopy(t, c, "hall-2.txt:14: no way out of the room\npack sounds  61%")

		// All of a plain block, and what is beside it.
		c.Log.Add(ntconsole.KindOutput, "one\ntwo")
		c.Feed.Add(Info{Title: "end"})
		press(c, "ctrl+o", "up", "shift+down", "ctrl+c")
		wantCopy(t, c, "one\ntwo\nend")
		press(c, "ctrl+o", "up", "shift+up", "ctrl+c")
		wantCopy(t, c, "pack sounds  61%\none\ntwo")
		press(c, "ctrl+o", "up", "right", "down", "shift+up", "ctrl+c")
		wantCopy(t, c, "one\ntwo")

		// Moving on without shift drops the selection.
		press(c, "ctrl+o", "shift+up", "up")
		if c.HasSelection() {
			t.Error("up keeps the selection")
		}
		wantMarked(t, c, "one|two")
	})
}

// The end that moves stays in view.
func TestSelectScrolls(t *testing.T) {
	c := newCon(t, 40, 8)
	steps(c, 30, 0)
	press(c, "ctrl+o")
	for range 20 {
		press(c, "shift+up")
	}
	if got := rows(c)[0]; got != "  step 9" {
		t.Errorf("the first row is %q", got)
	}
	if text, _ := c.Selection(); strings.Count(text, "\n") != 20 {
		t.Errorf("selected %q", text)
	}
	press(c, "esc")
	wantMarked(t, c, "step 29") // back where it began
}

func TestEscSteps(t *testing.T) {
	atSizes(t, func(t *testing.T, c *Console, bs []*Block) {
		press(c, "ctrl+o", "up", "right", "shift+down")
		for _, want := range []string{"hall-2.txt:14: no way out of the room", "compile maps 2.1 s"} {
			if !c.Busy() || !press(c, "esc") {
				t.Error("esc is not for the console")
			}
			wantMarked(t, c, want)
		}
		if !c.Busy() || !press(c, "esc") || c.Busy() {
			t.Error("the last esc does not end browsing")
		}
		atPrompt(t, c, "")
	})
}

func TestMarkOutlivesTyping(t *testing.T) {
	atSizes(t, func(t *testing.T, c *Console, bs []*Block) {
		var seen []*Block
		command(t, c, "use", func(*ntconsole.Ctx) error {
			b, ok := c.Marked()
			if ok != (b != nil) {
				t.Error("Marked's results do not agree")
			}
			seen = append(seen, b)
			return nil
		})
		press(c, "ctrl+o", "up")
		enter(c, "/use ")
		if len(seen) != 1 || seen[0] != bs[1] {
			t.Fatalf("the command saw %v", seen)
		}
		atPrompt(t, c, "")

		// An enter that accepts a completion first.
		press(c, "ctrl+o", "up", "up") // compile maps, over the line entered
		typeText(c, "/us")
		press(c, "tab")
		if b, _ := c.Marked(); b != bs[1] {
			t.Error("a completion ends the mark")
		}
		press(c, "enter")
		if len(seen) == 1 {
			press(c, "enter")
		}
		if len(seen) != 2 || seen[1] != bs[1] {
			t.Errorf("the command saw %v", seen)
		}
		if _, ok := c.Marked(); ok {
			t.Error("marked after the line has run")
		}
		enter(c, "/use ")
		if len(seen) != 3 || seen[2] != nil {
			t.Error("a later command saw a mark")
		}

		// Esc closes the menu, then drops the mark.
		press(c, "ctrl+o")
		typeText(c, "/")
		press(c, "esc")
		if _, ok := c.Marked(); !ok || !c.Busy() || len(c.Screen().List) != 0 {
			t.Error("esc does not close the menu first")
		}
		if !press(c, "esc") || c.Busy() {
			t.Error("esc does not drop the mark")
		}
		// A press of the mouse does too, and ends browsing.
		c.Editor.Reset()
		p := newPointer(t, c)
		press(c, "ctrl+o", "x")
		p.press(0, c.h-1)
		atPrompt(t, c, "x")
		press(c, "ctrl+o")
		p.press(0, c.h-1)
		atPrompt(t, c, "x")
		press(c, "ctrl+o")
		p.after(0, ntconsole.MouseWheelUp, 0, 0)
		if _, ok := c.Marked(); !ok {
			t.Error("the wheel ends browsing")
		}
	})
}

func TestCommandCanBrowse(t *testing.T) {
	c := newConOf(t, 40, 8, ntconsole.Options{Slash: true})
	steps(c, 30, 1)
	var got bool
	command(t, c, "look", func(*ntconsole.Ctx) error {
		got = c.Browse()
		return nil
	})
	for _, before := range [][]string{nil, {"ctrl+o", "up", "up"}, {"ctrl+home"}} {
		press(c, before...)
		within(t, 2*time.Second, "a command that browses", func() { enter(c, "/look") })
		if !got || !c.Busy() {
			t.Fatal("not browsing after the command")
		}
		wantMarked(t, c, "> /look")
		press(c, "esc")
		atPrompt(t, c, "")
	}
}

func TestMarkedSharedRow(t *testing.T) {
	atSizes(t, func(t *testing.T, c *Console, bs []*Block) {
		c.SetDetail(Summary)
		press(c, "ctrl+o")
		if b, ok := c.Marked(); ok || b != nil {
			t.Error("a shared row is a marked block")
		}
		if !c.Busy() {
			t.Error("not busy on a shared row")
		}
		wantHint(t, c, hintClosed)
		press(c, "enter")
		if !bs[0].run.open {
			t.Error("enter does not open it")
		}
		wantHint(t, c, hintOpen)
		press(c, "right") // to the first title under it
		wantMarked(t, c, "fetch sprites 0.4 s")
		press(c, "up", "left")
		if bs[0].run.open {
			t.Error("left does not close it")
		}
		press(c, "x") // it stands for several, so nothing stays marked
		atPrompt(t, c, "x")
		if c.Busy() {
			t.Error("busy after typing over a shared row")
		}

		// A marked block that comes under one.
		press(c, "ctrl+t")
		press(c, "ctrl+o", "up", "right", "ctrl+t", "ctrl+t")
		wantHint(t, c, hintClosed)
		if _, ok := c.Marked(); ok || !c.Busy() {
			t.Error("the mark did not move to the shared row")
		}
	})
}

func TestOutputKeepsMarkInView(t *testing.T) {
	atSizes(t, func(t *testing.T, c *Console, bs []*Block) {
		steps(c, 30, 0)
		press(c, "ctrl+o", "up", "up")
		wantMarked(t, c, "step 27")
		for i := range 60 {
			c.Log.Add(ntconsole.KindOutput, fmt.Sprint("new ", i))
			c.Screen()
		}
		wantMarked(t, c, "step 27")
		wantFollowing(t, c, false)
		if got := rowOf(c, "step 27"); got != 0 {
			t.Errorf("the marked row is on row %d", got)
		}
		// All at once, at another size, and of a line that wraps.
		press(c, "ctrl+end")
		wantMarked(t, c, "")
		press(c, "esc", "ctrl+o", "right")
		c.Feed.Add(Info{Title: "x", Open: true}).Append(ntconsole.Line{{Text: strings.Repeat("word ", 40)}})
		press(c, "esc", "down", "right")
		if !strings.HasPrefix(marked(c), "word word") {
			t.Fatalf("marked %q", marked(c))
		}
		c.SetSize(20, c.h, nil)
		steps(c, 40, 0)
		if got := marked(c); !strings.HasPrefix(got, "word word") || !strings.HasPrefix(rows(c)[0], "  word") {
			t.Errorf("marked %q in:\n%s", got, strings.Join(rows(c), "\n"))
		}
	})
}

func TestMarkedBlockGoes(t *testing.T) {
	setup := func(keys ...string) (*Console, *Block) {
		c := newConOf(t, 40, 8, ntconsole.Options{LogMax: 6})
		b := c.Feed.Add(Info{Title: "a", Open: true})
		addLines(b, 3)
		press(c, keys...)
		return c, b
	}
	for _, keys := range [][]string{{"ctrl+o"}, {"ctrl+o", "right"}, {"ctrl+o", "x"}, {"ctrl+o", "shift+down"}} {
		c, _ := setup(keys...)
		c.Screen()
		add(c.Feed, "1", "2", "3", "4", "5")
		if _, ok := c.Marked(); ok || c.Busy() {
			t.Errorf("%v: a block that was dropped is marked", keys)
		}
		if got := rows(c)[7]; !strings.HasPrefix(got, ">") {
			t.Errorf("%v: the prompt's row is %q", keys, got)
		}
		c, _ = setup(keys...)
		c.Clear()
		if _, ok := c.Marked(); ok || c.Busy() {
			t.Errorf("%v: a block that was cleared is marked", keys)
		}
		c, b := setup(keys...)
		b.Replace(ntconsole.Line{{Text: "new"}}, ntconsole.Line{{Text: "text"}})
		if got, ok := c.Marked(); got != b || !ok {
			t.Errorf("%v: replaced, the block is not marked", keys)
		}
		wantMarked(t, c, "a")
	}

	// The oldest lines of a block, dropped by the limit.
	c, b := setup("ctrl+o", "right", "down")
	wantMarked(t, c, "a line 1")
	addLines(b, 5)
	if got := marked(c); got != "a line 0" { // the first that is left of the new ones
		t.Errorf("marked %q in:\n%s", got, strings.Join(rows(c), "\n"))
	}
	// Closed by the program while a line in it is marked.
	b.Update(func(i *Info) { i.Open = false })
	wantMarked(t, c, "a")

	// A shared row outlives its first block.
	c = newConOf(t, 40, 8, ntconsole.Options{LogMax: 4})
	c.SetDetail(Summary)
	add(c.Feed, "1", "2", "3", "4")
	press(c, "ctrl+o")
	wantMarked(t, c, "1, 2, 3, 4")
	add(c.Feed, "5", "6")
	wantMarked(t, c, "3, 4, 5, 6")
	add(c.Feed, "7", "8", "9", "10") // the same row, though nothing it began with is left
	wantMarked(t, c, "7, 8, 9, 10")
	c.Log.Add(ntconsole.KindOutput, "a\nb\nc\nd")
	wantMarked(t, c, "")
}

// Plain text that a program empties for a moment stays marked.
func TestMarkOnEmptiedText(t *testing.T) {
	c := newCon(t, 40, 8)
	add(c.Feed, "before")
	b := c.Feed.Add(Info{})
	fmt.Fprintln(b, "one")
	press(c, "ctrl+o", "right")
	b.Replace()
	wantMarked(t, c, "")
	press(c, "right", "left", "enter", "shift+down", "shift+up", "ctrl+t")
	if got, ok := c.Marked(); got != b || !ok {
		t.Error("the mark is gone")
	}
	fmt.Fprintln(b, "two")
	wantMarked(t, c, "two")
	b.Replace()
	press(c, "up")
	wantMarked(t, c, "before")
}

// Lines selected with the keys whose text a program takes away are not
// selected any more, and what is marked is their block.
func TestSelectedLinesEmptied(t *testing.T) {
	c := newCon(t, 40, 8)
	b := c.Feed.Add(Info{})
	fmt.Fprintln(b, "one\ntwo")
	press(c, "ctrl+o", "shift+down")
	if !c.HasSelection() {
		t.Fatal("nothing is selected")
	}
	b.Replace()
	wantMarked(t, c, "")
	if got, ok := c.Marked(); got != b || !ok || c.HasSelection() {
		t.Errorf("marked %v, %v; selected %v", got, ok, c.HasSelection())
	}
	fmt.Fprintln(b, "three")
	wantMarked(t, c, "three")
}

// A blank line that is marked can be seen.
func TestMarkedBlankLine(t *testing.T) {
	c := newCon(t, 40, 8)
	fmt.Fprint(c.Feed.Add(Info{Title: "a", Open: true}), "one\n\ntwo\n")
	press(c, "ctrl+o", "right", "down")
	log := c.Screen().Log
	l := log[len(log)-2]
	if last := l[len(l)-1]; last.Role != ntconsole.RoleSelection || last.Text != " " {
		t.Errorf("the blank line is drawn %+v", l)
	}
	press(c, "ctrl+c")
	wantCopy(t, c, "")
}

// Everything the mouse does, the keys do too, for whole lines.
func TestKeysMatchMouse(t *testing.T) {
	type result struct {
		rows []string
		copy string
	}
	for _, tt := range []struct {
		name  string
		mouse func(c *Console, p *pointer)
		keys  []string
		long  bool // more than fits
	}{
		{"click", func(c *Console, p *pointer) { p.click(4, rowOf(c, "fetch sprites")) }, []string{"ctrl+o", "up", "up", "enter", "esc"}, false},
		{"click to close", func(c *Console, p *pointer) { p.click(4, rowOf(c, "compile maps")) }, []string{"ctrl+o", "up", "left", "esc"}, false},
		{"more below", func(c *Console, p *pointer) {
			press(c, "ctrl+home")
			p.press(4, c.h-2)
		}, []string{"ctrl+home", "ctrl+end"}, true},
		{"drag", func(c *Console, p *pointer) {
			p.dragFrom(4, rowOf(c, "compile maps"), c.w-1, rowOf(c, "the room"))
			press(c, "esc")
		}, []string{"ctrl+o", "up", "shift+down", "ctrl+c"}, false},
		{"triple click", func(c *Console, p *pointer) {
			p.quick(3, 6, rowOf(c, "hall-2.txt"))
			press(c, "esc")
		}, []string{"ctrl+o", "up", "right", "ctrl+c"}, false},
		{"wheel", func(c *Console, p *pointer) { p.after(0, ntconsole.MouseWheelUp, 1, 1) }, []string{"shift+up", "shift+up", "shift+up"}, true},
	} {
		atSizes(t, func(t *testing.T, c *Console, bs []*Block) {
			do := func(c *Console, bs []*Block, fn func()) result {
				addLines(bs[0], 4)
				if tt.long {
					steps(c, 60, 0)
				}
				fn()
				text, _ := c.TakeCopy()
				return result{rows(c), text}
			}
			c2 := newConOf(t, c.w, c.h, ntconsole.Options{Slash: true})
			c2.Log.Add(ntconsole.KindEcho, "> /build all")
			bs2 := fillSampleBlocks(c2.Feed)
			a := do(c, bs, func() { tt.mouse(c, newPointer(t, c)) })
			b := do(c2, bs2, func() { press(c2, tt.keys...) })
			if !slices.Equal(a.rows, b.rows) || a.copy != b.copy {
				t.Errorf("%s: the mouse gives %q and\n%s\nthe keys %q and\n%s", tt.name, a.copy, strings.Join(a.rows, "\n"), b.copy, strings.Join(b.rows, "\n"))
			}
		})
	}
}

// What the mouse does that has no key, in a small panel and in a large one. The
// rest is in TestKeysMatchMouse.
func TestMouseWithoutKeys(t *testing.T) {
	atSizes(t, func(t *testing.T, c *Console, bs []*Block) {
		p := newPointer(t, c)
		p.quick(3, 6, rowOf(c, "fetch sprites"))
		if !c.IsOpen(bs[0]) || c.HasSelection() {
			t.Errorf("after three quick clicks: open %v, selection %v", c.IsOpen(bs[0]), c.HasSelection())
		}
		c.SetOpen(bs[0], false)
		p.now = p.now.Add(time.Second)
		p.quick(2, 6, rowOf(c, "hall-2.txt"))
		wantCopy(t, c, "hall-2.txt:14:")

		c.CopyOnRelease = false
		p.now = p.now.Add(time.Second)
		p.dragFrom(2, rowOf(c, "hall-2.txt"), 8, rowOf(c, "hall-2.txt"))
		wantCopy(t, c, "")
		wantSelection(t, c, "hall-2.")
		press(c, "ctrl+c")
		wantCopy(t, c, "hall-2.")
	})
}

func TestHintFits(t *testing.T) {
	for w := 1; w <= 80; w++ {
		c := newCon(t, w, 8)
		fillSampleBlocks(c.Feed)
		for _, keys := range [][]string{{"ctrl+o"}, {"up"}, {"right"}} {
			press(c, keys...)
			all := ntconsole.Layout(c.Screen(), w, 8)
			l := all[7]
			cursors := 0
			for _, sp := range l {
				if sp.Role == ntconsole.RoleCursor {
					cursors++
				}
			}
			text := strings.TrimRight(l.Text(), " ")
			if cursors != 1 || ansi.StringWidth(l.Text()) > w {
				t.Errorf("at %d cells the hint is %+v", w, l)
			}
			first := "↑↓ move"
			if keys[0] == "right" {
				first = "↑↓ line"
			}
			if w >= 8 && !strings.HasPrefix(text, first) || !strings.HasPrefix(hintClosed+"\n"+hintOpen+"\n"+hintLine, text) && !strings.Contains("\n"+hintOpen+"\n"+hintLine, "\n"+text) {
				t.Errorf("at %d cells the hint is %q", w, text)
			}
			if w >= 8 && strings.HasSuffix(text, "·") {
				t.Errorf("at %d cells the hint is %q", w, text)
			}
		}
	}
}

// Browsing from the middle of a long block shows its title. The view goes back
// to where it was with the prompt, or with the lines.
func TestBrowseFromLongBlock(t *testing.T) {
	for _, back := range []bool{false, true} {
		var c *Console
		var b *Block
		var want []string
		begin := func() {
			c = newCon(t, 32, 9)
			steps(c, 3, 0)
			b = c.Feed.Add(Info{Title: "story", Open: true, State: Running})
			addLines(b, 40)
			if back {
				press(c, "pgup", "pgup")
			}
			want = rows(c)
			press(c, "ctrl+o")
			if got := rowOf(c, "▾"); got != 0 {
				t.Fatalf("the title is on row %d:\n%s", got, strings.Join(rows(c), "\n"))
			}
		}
		same := func(what string) {
			t.Helper()
			if got := rows(c); !slices.Equal(got[:8], want[:8]) {
				t.Errorf("back %v, %s:\n%s\nwant:\n%s", back, what, strings.Join(got, "\n"), strings.Join(want, "\n"))
			}
		}

		begin()
		press(c, "esc")
		same("esc")

		begin()
		press(c, "x")
		same("typing")

		begin()
		press(c, "down")
		same("down")

		begin()
		press(c, "ctrl+c")
		same("ctrl+c")
		wantCopy(t, c, b.Text())

		begin()
		press(c, "right")
		same("right")
		press(c, "ctrl+c")
		same("right, ctrl+c")
		wantCopy(t, c, strings.TrimSpace(want[0]))

		begin()
		press(c, "right", "esc")
		if got := rowOf(c, "▾"); got != 0 {
			t.Errorf("back %v: esc leaves the lines with the title on row %d", back, got)
		}
		press(c, "esc")
		same("right, esc, esc")

		// Not once it was scrolled since, or something else was marked.
		for _, k := range []string{"pgdown", "up"} {
			begin()
			press(c, k)
			stays := rows(c)
			press(c, "x")
			if got := rows(c); !slices.Equal(got[:8], stays[:8]) {
				t.Errorf("back %v, %s and typing:\n%s\nwant:\n%s", back, k, strings.Join(got, "\n"), strings.Join(stays, "\n"))
			}
		}
	}
}

// Typing while browsing goes to the line, not to a search that was going on
// and has been out of sight since.
func TestTypingEndsHiddenSearch(t *testing.T) {
	var got string
	c := newConOf(t, 60, 9, ntconsole.Options{Slash: true})
	if err := c.Registry.Register(ntconsole.Command{Name: "retry", Run: func(*ntconsole.Ctx, ntconsole.Invocation) error {
		if b, ok := c.Marked(); ok {
			got = b.Info().Title
		}
		return nil
	}}); err != nil {
		t.Fatal(err)
	}
	enter(c, "/help retry")
	steps(c, 2, 1)
	press(c, "ctrl+r", "r", "ctrl+o", "up")
	enter(c, "/retry")
	if got != "step 0" {
		t.Errorf("/retry ran for %q, want step 0:\n%s", got, strings.Join(rows(c), "\n"))
	}
	// A line that was being typed goes on, with its menu.
	c.Editor.SetValue("")
	press(c, "/re", "ctrl+o", "t")
	if s := c.Screen(); !strings.HasSuffix(s.Prompt.Text(), "/ret") || len(s.List) == 0 {
		t.Errorf("the prompt is %q with %d rows over it", s.Prompt.Text(), len(s.List))
	}
}
