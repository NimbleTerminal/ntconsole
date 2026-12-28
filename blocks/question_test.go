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

// asker is a Console with a clock the test moves. got is what Done was given.
type asker struct {
	*Console
	now time.Time
	got []string
}

func newAsker(t *testing.T, w, h int) *asker {
	t.Helper()
	a := &asker{now: time.Unix(1000, 0)}
	a.Console = newConOf(t, w, h, ntconsole.Options{
		Slash:    true,
		Reserved: ntconsole.Actions{{ID: "quit", Keys: []string{"ctrl+x"}}},
		Now:      func() time.Time { return a.now },
	})
	return a
}

// askAtSizes runs a test in a small panel and in a large one, with the sample.
func askAtSizes(t *testing.T, fn func(t *testing.T, a *asker, bs []*Block)) {
	for _, size := range [][2]int{{40, 8}, {80, 30}} {
		t.Run(fmt.Sprintf("%dx%d", size[0], size[1]), func(t *testing.T) {
			a := newAsker(t, size[0], size[1])
			a.Log.Add(ntconsole.KindEcho, "> /build all")
			fn(t, a, fillSampleBlocks(a.Feed))
		})
	}
}

func (a *asker) question(text, body string) ntconsole.Question {
	return ntconsole.Question{Text: text, Body: body, Done: func(answer string) error {
		a.got = append(a.got, answer)
		return nil
	}}
}

// ask asks with the default answers.
func (a *asker) ask(text, body string) { a.Ask(a.question(text, body)) }

// askLive asks a question that goes away when the function returned is called.
func (a *asker) askLive(text, body string) (gone func()) {
	live := true
	q := a.question(text, body)
	q.Live = func() bool { return live }
	a.Ask(q)
	return func() { live = false }
}

func (a *asker) wait(ms int) { a.now = a.now.Add(time.Duration(ms) * time.Millisecond) }

// ready draws the question and lets its 400 ms pass.
func (a *asker) ready() {
	a.Screen()
	a.wait(400)
}

// wheel turns the wheel over s.
func (a *asker) wheel(s ntconsole.Screen, up bool) {
	ev := ntconsole.Mouse{Action: ntconsole.MouseWheelDown, X: 0, Y: 0, Time: a.now}
	if up {
		ev.Action = ntconsole.MouseWheelUp
	}
	a.Mouse(ev, s, a.w, a.h, nil)
}

func (a *asker) wantGot(t *testing.T, what string, want ...string) {
	t.Helper()
	if !slices.Equal(a.got, want) {
		t.Fatalf("%s: got %q, want %q", what, a.got, want)
	}
}

// wantAsking fails unless text is the question showing; "" is none.
func (a *asker) wantAsking(t *testing.T, what, want string) {
	t.Helper()
	if text, ok := a.Asking(); text != want || ok != (want != "") {
		t.Fatalf("%s: asking %q, %v; want %q", what, text, ok, want)
	}
}

const (
	answers = "y yes · n no"
	files40 = "file 1\nfile 2\nfile 3\nfile 4\nfile 5\nfile 6\nfile 7\nfile 8\nfile 9\nfile 10\n" +
		"file 11\nfile 12\nfile 13\nfile 14\nfile 15\nfile 16\nfile 17\nfile 18\nfile 19\nfile 20\n" +
		"file 21\nfile 22\nfile 23\nfile 24\nfile 25\nfile 26\nfile 27\nfile 28\nfile 29\nfile 30\n" +
		"file 31\nfile 32\nfile 33\nfile 34\nfile 35\nfile 36\nfile 37\nfile 38\nfile 39\nfile 40"
)

// It can be answered from the moment its last row has been drawn, and not before.
func TestNoAnswerUntilAllOfItWasDrawn(t *testing.T) {
	long := strings.Repeat("some words ", 90) + "END"
	for _, size := range [][2]int{{40, 8}, {80, 30}} {
		for _, f := range []*ntconsole.Frame{nil, {}} {
			for _, q := range [][2]string{{"Delete it? END", ""}, {long, ""}, {"Delete?", files40 + "\nEND"}} {
				for name, meanwhile := range map[string]func(a *asker, i int){
					"nothing": func(*asker, int) {},
					"output": func(a *asker, i int) {
						a.Log.Add(ntconsole.KindOutput, fmt.Sprint("line ", i))
						a.Feed.Add(Info{Title: fmt.Sprint("job ", i)})
					},
					"cleared": func(a *asker, _ int) { a.Run("/clear") },
					"scrolled back": func(a *asker, i int) {
						if len(a.got) == 0 && a.Screen().Following {
							t.Fatalf("%v, step %d: the blocks are not scrolled back", size, i)
						}
					},
					"resized": func(a *asker, i int) { a.SetSize(size[0], size[1]+i%2, f) },
					"narrowed": func(a *asker, i int) { // a few times: each goes back to its start
						if i < 4 {
							a.SetSize(size[0]-i%2, size[1], f)
						}
					},
					"opened and closed": func(a *asker, i int) { a.SetOpen(a.Feed.Blocks()[i%3], i%2 == 0) },
				} {
					a := newAsker(t, 0, 0)
					a.SetSize(size[0], size[1], f)
					steps(a.Console, 3, 3)
					if name == "scrolled back" {
						steps(a.Console, 60, 0)
						press(a.Console, "pgup", "pgup")
					}
					a.ask(q[0], q[1])
					seen := false
					for i := 0; len(a.got) == 0; i++ {
						if i == 500 {
							t.Fatalf("%v %s: it can never be answered", size, name)
						}
						w, h := a.w, a.h
						if f != nil {
							w, h = w+2, h+2
						}
						for _, l := range ntconsole.LayoutFramed(a.Screen(), w, h, f) {
							seen = seen || strings.Contains(l.Text(), "END")
						}
						a.wait(500)
						press(a.Console, "y")
						if answered := len(a.got) > 0; answered != seen {
							t.Fatalf("%v %s, step %d: answered %v, its end drawn %v", size, name, i, answered, seen)
						}
						meanwhile(a, i)
						press(a.Console, "shift+down")
					}
				}
			}
		}
	}
}

// A line typed without a pause answers nothing, however long the question has
// shown, if it does not begin with an answer's key.
func TestTypingDoesNotAnswer(t *testing.T) {
	askAtSizes(t, func(t *testing.T, a *asker, _ []*Block) {
		for _, line := range []string{"try again", "why is that", "only the lamp", "/play"} {
			a.got = nil
			a.ask("Delete?", "")
			a.Screen()
			a.wait(10_000) // another part of the program has the keys
			for _, r := range line {
				a.wait(80)
				typeText(a.Console, string(r))
				a.Screen()
			}
			a.wantGot(t, line)
			a.wantAsking(t, line, "Delete?")
			if s := a.Screen(); s.Prompt[0].Role != ntconsole.RoleMuted {
				t.Errorf("%s: the answers are open: %v", line, s.Prompt)
			}
			a.wait(400)
			press(a.Console, "y")
			a.wantGot(t, line+", and y after a pause", "yes")
		}
	})
}

// A console that was hidden, and had no size meanwhile, has shown nothing yet
// when it has one again. What was read stays read, and the view is as it was.
func TestAskedWhileHidden(t *testing.T) {
	askAtSizes(t, func(t *testing.T, a *asker, _ []*Block) {
		steps(a.Console, 60, 0)
		w, h := a.w, a.h
		for _, body := range []string{"", files40} {
			a.got = nil
			press(a.Console, "pgup", "shift+up")
			wantFollowing(t, a.Console, false)
			want := rows(a.Console)
			gone := a.askLive("Delete?", body)
			a.ready()
			if body != "" {
				press(a.Console, "ctrl+end")
				a.Screen()
			}
			a.SetSize(0, 0, nil)
			a.Feed.Add(Info{Title: "output meanwhile"})
			a.wait(600_000)
			a.SetSize(w, h, nil)
			press(a.Console, "y")
			a.wantGot(t, "before a frame")
			if s := a.Screen(); s.Prompt[0].Role != ntconsole.RoleMuted {
				t.Errorf("the answers are open in the first frame: %v", s.Prompt)
			}
			a.wait(10)
			press(a.Console, "y")
			a.wantGot(t, "10 ms after it shows again")
			gone()
			if got := rows(a.Console); !slices.Equal(got, want) {
				t.Errorf("the view is\n%s\nand was\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
			}
			a.ask("Delete?", "")
			a.ready()
			press(a.Console, "y")
			a.wantGot(t, "another", "yes")
		}
	})
}

func TestAskWhileBrowsing(t *testing.T) {
	askAtSizes(t, func(t *testing.T, a *asker, bs []*Block) {
		press(a.Console, "ctrl+o", "up")
		wantMarked(t, a.Console, "compile maps 2.1 s")
		a.ask("Delete?", "")
		if a.Browse() {
			t.Error("Browse is true before the question is drawn")
		}
		is := func(what string) {
			t.Helper()
			got := rows(a.Console)
			if got[a.h-1] != answers || got[a.h-2] != "Delete?" {
				t.Errorf("%s: the last rows are %q", what, got[a.h-2:])
			}
			if a.Browse() {
				t.Errorf("%s: Browse is true", what)
			}
			if b, ok := a.Marked(); b != bs[1] || !ok {
				t.Errorf("%s: the block is not marked any more", what)
			}
			wantMarked(t, a.Console, "compile maps 2.1 s")
		}
		is("asked")
		for _, k := range []string{"alt+up", "up", "ctrl+o", "enter", "right", "left", "down"} {
			if !press(a.Console, k) {
				t.Errorf("%s was returned to the program", k)
			}
			is(k)
		}
		if !a.IsOpen(bs[1]) {
			t.Error("a key closed the block")
		}
		a.wait(400)
		press(a.Console, "y")
		a.wantGot(t, "y", "yes")
		if b, ok := a.Marked(); b != bs[1] || !ok {
			t.Error("the answer ended the mark")
		}
		if got := rows(a.Console)[a.h-1]; got != ">" {
			t.Errorf("after the answer the prompt's row is %q", got)
		}
		enter(a.Console, "/nothing")
		if _, ok := a.Marked(); ok {
			t.Error("marked after a line has run")
		}
	})
}

// So does a key that comes before a frame, though the question then goes away.
func TestKeyWhileBrowsingAndAsked(t *testing.T) {
	askAtSizes(t, func(t *testing.T, a *asker, bs []*Block) {
		for _, k := range []string{"x", "up", "pgdown"} {
			press(a.Console, "ctrl+o", "up")
			gone := a.askLive("Delete?", "")
			press(a.Console, k)
			gone()
			if got := rows(a.Console)[a.h-1]; got != ">" {
				t.Errorf("after %s the prompt's row is %q", k, got)
			}
			if b, ok := a.Marked(); b != bs[1] || !ok {
				t.Errorf("after %s the block is not marked any more", k)
			}
			press(a.Console, "esc")
		}
	})
}

// A question asked while browsing leaves the prompt that browsing has hidden as
// it was, and the key that comes before a frame has shown it does nothing.
func TestAskOverHiddenPrompt(t *testing.T) {
	for name, keys := range map[string][]string{
		"a line":     {"h", "a", "l", "f"},
		"the menu":   {"/"},
		"the search": {"ctrl+r", "b"},
	} {
		askAtSizes(t, func(t *testing.T, a *asker, _ []*Block) {
			enter(a.Console, "/build")
			press(a.Console, keys...)
			prompt := func() []string {
				s := a.Screen()
				s.Log = nil
				return rowsOf(s, a.w, a.h)
			}
			want := prompt()
			press(a.Console, "ctrl+o")
			a.ask("Delete?", "")
			for _, k := range []string{"x", "esc", "up", "alt+up", "pgdown", "n"} {
				press(a.Console, k) // not drawn yet
				a.wait(500)
			}
			a.wantGot(t, name+", before a frame")
			a.wantAsking(t, name+", before a frame", "Delete?")
			a.ready()
			press(a.Console, "y")
			a.wantGot(t, name, "yes")
			if got := prompt(); !slices.Equal(got, want) {
				t.Errorf("%s: after the answer\n%s\nwant\n%s", name, strings.Join(got, "\n"), strings.Join(want, "\n"))
			}
		})
	}
}

func TestAskScrolledBack(t *testing.T) {
	askAtSizes(t, func(t *testing.T, a *asker, _ []*Block) {
		steps(a.Console, 60, 0)
		a.SetDetail(Verbose)
		back := func() {
			t.Helper()
			press(a.Console, "ctrl+end", "pgup", "shift+up")
			wantFollowing(t, a.Console, false)
		}
		last := func(what, want string) {
			t.Helper()
			wantFollowing(t, a.Console, true)
			if got := rows(a.Console)[a.h-2]; got != want {
				t.Errorf("%s: the last row is %q, want %q", what, got, want)
			}
		}
		back()
		a.ask("Delete?", "")
		a.ready()
		press(a.Console, "x")
		wantFollowing(t, a.Console, false)
		a.wait(400)
		press(a.Console, "y")
		last("answered", "Delete? yes")

		// What else is logged while it has a key is no answer.
		back()
		q := a.question("Delete?", "")
		q.Live = func() bool { a.Log.Add(ntconsole.KindInfo, "saved"); return true }
		a.Ask(q)
		press(a.Console, "x")
		wantFollowing(t, a.Console, false)
		press(a.Console, "ctrl+c")

		back()
		a.ask("Delete?", files40)
		press(a.Console, "ctrl+c")
		last("dismissed", "Delete? no answer")

		// Also when its text is not what the program wrote.
		for _, s := range append([]string{""}, hostile...) {
			back()
			a.ask(s, "")
			press(a.Console, "ctrl+c")
			if _, asking := a.Asking(); asking || !a.Screen().Following {
				t.Errorf("%q: asking %v, or the view is still scrolled back", s, asking)
			}
		}

		// One that goes by itself moves nothing.
		for _, body := range []string{"", "a.txt\nb.txt", files40} {
			back()
			want := rows(a.Console)
			gone := a.askLive("Delete?", body)
			a.ready()
			a.Feed.Add(Info{Title: "output meanwhile"})
			a.Screen()
			gone()
			if got := rows(a.Console); !slices.Equal(got, want) {
				t.Errorf("gone, the view is\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
			}
		}
	})
}

func TestAskScrollingKeys(t *testing.T) {
	askAtSizes(t, func(t *testing.T, a *asker, _ []*Block) {
		steps(a.Console, 60, 0)
		before := rows(a.Console)
		gone := a.askLive("Delete?", "a.txt\nb.txt")
		page := a.h - 1 - 3 - 1 // the rows of blocks, less the marker's
		for name, up := range map[string]func(){
			"pgup":      func() { press(a.Console, "pgup") },
			"the wheel": func() { a.wheel(a.Screen(), true) },
		} {
			n := page
			if name == "the wheel" {
				n = 3
			}
			up()
			got := rows(a.Console)
			if want := fmt.Sprint("  step ", 59-1-n); got[a.h-6] != want || got[a.h-5] != moreBelow || !slices.Equal(got[a.h-4:], []string{"Delete?", "│ a.txt", "│ b.txt", answers}) {
				t.Errorf("%s shows, over a question of 3 rows,\n%s\nwant %q last", name, strings.Join(got, "\n"), want)
			}
			press(a.Console, "ctrl+end")
		}
		gone()

		gone = a.askLive("Delete?", files40)
		first := func(what, want string) {
			t.Helper()
			if got := rows(a.Console)[0]; got != want {
				t.Errorf("%s: the first row is %q, want %q", what, got, want)
			}
		}
		first("a question of 41 rows", "Delete?")
		press(a.Console, "pgdown")
		first("pgdown", fmt.Sprint("│ file ", min(a.h-2, 41-(a.h-1))))
		press(a.Console, "pgup")
		first("pgup", "Delete?")
		a.wheel(a.Screen(), false)
		first("the wheel, down", "│ file 3")
		a.wheel(a.Screen(), true)
		first("the wheel, up", "Delete?")
		a.wheel(a.Screen(), true)
		press(a.Console, "ctrl+end", "ctrl+home", "shift+up", "pgup")
		gone()
		if got := rows(a.Console); !slices.Equal(got, before) {
			t.Errorf("the blocks have moved to\n%s", strings.Join(got, "\n"))
		}
	})
}

// Turned a notch a frame, the wheel passes no row that was not drawn.
func TestWheelShowsEveryRow(t *testing.T) {
	want := append([]string{"Delete?"}, strings.Split(files40, "\n")...)
	for _, c := range []struct {
		w, h  int
		frame *ntconsole.Frame
	}{{40, 2, nil}, {40, 3, nil}, {40, 4, nil}, {40, 8, nil}, {80, 30, nil}, {12, 5, &ntconsole.Frame{}}} {
		a := newAsker(t, 0, 0)
		a.SetSize(c.w, c.h, c.frame)
		steps(a.Console, 5, 0)
		a.ask(want[0], files40)
		seen := map[string]bool{}
		for i := 0; len(a.got) == 0; i++ {
			if i == 50 {
				t.Fatalf("%d×%d: it can never be answered", c.w, c.h)
			}
			s := a.Screen()
			for _, l := range ntconsole.LayoutFramed(s, c.w, c.h, c.frame) {
				seen[strings.Trim(l.Text(), "│ ")] = true
			}
			a.wait(400)
			press(a.Console, "y")
			a.Mouse(ntconsole.Mouse{Action: ntconsole.MouseWheelDown, X: 1, Y: 1}, s, c.w, c.h, c.frame)
		}
		for _, row := range want {
			if !seen[row] {
				t.Errorf("%d×%d: answered, and %q was never drawn", c.w, c.h, row)
			}
		}
	}
}

func TestClickUnderAQuestion(t *testing.T) {
	for _, f := range []*ntconsole.Frame{nil, {Title: "console"}} {
		askAtSizes(t, func(t *testing.T, a *asker, bs []*Block) {
			edge := 0
			if f != nil {
				edge = 1
				a.SetSize(a.w+2, a.h+2, f)
			}
			a.ask("Delete?", "a.txt\nb.txt")
			p := newPointer(t, a.Console)
			p.f = f
			for i, title := range []string{"fetch sprites", "compile maps", "pack sounds"} {
				for range 2 {
					was := a.IsOpen(bs[i])
					p.click(6+edge, edge+rowOf(a.Console, title))
					if a.IsOpen(bs[i]) == was {
						t.Errorf("a click on %q does not open or close it", title)
					}
				}
			}
			want := rows(a.Console)
			for _, row := range []string{"Delete?", "a.txt", "b.txt", answers} {
				if y := edge + rowOf(a.Console, row); !p.press(6+edge, y) || p.release(6+edge, y) {
					t.Errorf("a press on %q is not used, or its release is", row)
				}
				if got := rows(a.Console); !slices.Equal(got, want) {
					t.Errorf("a click on %q made\n%s", row, strings.Join(got, "\n"))
				}
			}
			a.wantAsking(t, "clicked", "Delete?")
		})
	}
}

func TestQuestionTakesAllRows(t *testing.T) {
	for _, back := range []bool{false, true} {
		a := newAsker(t, 40, 8)
		bs := steps(a.Console, 20, 9)
		if back {
			press(a.Console, "pgup")
		}
		a.ask("Delete?", files40)
		all := func(what string) {
			t.Helper()
			s := a.Screen()
			if n := len(s.Log); n != 0 {
				t.Errorf("%s: %d rows of blocks", what, n)
			}
			for i, r := range rowsOf(s, a.w, a.h)[:max(0, a.h-1)] {
				if r != "Delete?" && !strings.HasPrefix(r, "│ file ") {
					t.Errorf("%s: row %d is %q", what, i, r)
				}
			}
			if s.Following == back && what == "asked" {
				t.Errorf("%s: following %v", what, s.Following)
			}
		}
		all("asked")
		within(t, 10*time.Second, "all that can be done", func() {
			for _, i := range []int{0, 10, 19} {
				a.SetOpen(bs[i], true)
				all("SetOpen")
				a.SetOpen(bs[i], false)
				all("SetOpen")
			}
			for range 3 {
				press(a.Console, "ctrl+t")
				all("ctrl+t")
			}
			p := newPointer(t, a.Console)
			for y := range 8 {
				p.press(3, y)
				p.release(3, y)
				p.dragFrom(3, y, 9, 7-y)
				all("the mouse")
			}
			for _, size := range [][2]int{{40, 2}, {40, 1}, {9, 3}, {1, 1}, {40, 8}} {
				a.SetSize(size[0], size[1], nil)
				all(fmt.Sprint("at ", size))
			}
			press(a.Console, "pgdown", "ctrl+t", "ctrl+o", "right")
			all("the keys")
		})
		for i, b := range bs {
			if b.hand > 0 {
				t.Errorf("a click opened block %d, which was not in view", i)
			}
		}
	}
}

// A frame without rows is told from another by the question in it.
func TestMarkerOverAQuestion(t *testing.T) {
	a := newAsker(t, 40, 8)
	steps(a.Console, 20, 0)
	press(a.Console, "pgup")
	gone := a.askLive("Delete?", "1\n2\n3\n4\n5")
	s := a.Screen()
	if got := rowsOf(s, 40, 8)[:2]; !slices.Equal(got, []string{moreBelow, "Delete?"}) {
		t.Fatalf("the first rows are %q", got)
	}
	gone()
	a.ask("Delete?", files40)
	a.Screen()
	if _, where := a.hit(s, 40, 8, nil, 3, 0); where != hitMore {
		t.Errorf("the marker drawn is hit as %d, want %d", where, hitMore)
	}
}

// Nor by the number of its lines, which may wrap onto more rows.
func TestMarkerOverAQuestionOfAsManyLines(t *testing.T) {
	a := newAsker(t, 40, 8)
	steps(a.Console, 20, 0)
	press(a.Console, "pgup")
	gone := a.askLive("Delete?", "1\n2\n3\n4\n5")
	s := a.Screen()
	if got := rowsOf(s, 40, 8)[:2]; !slices.Equal(got, []string{moreBelow, "Delete?"}) {
		t.Fatalf("the first rows are %q", got)
	}
	gone()
	a.ask("Delete?", "1\n2\n3\n4\n"+strings.Repeat("word ", 9))
	a.Screen()
	if _, where := a.hit(s, 40, 8, nil, 3, 0); where != hitMore {
		t.Errorf("the marker drawn is hit as %d, want %d", where, hitMore)
	}
}

// The program is woken to draw the question, and at the end of its 400 ms to draw
// the answers as open.
func TestAskWakes(t *testing.T) {
	c := newConOf(t, 40, 8, ntconsole.Options{})
	select {
	case <-c.Log.Changed(): // what came before
	default:
	}
	c.Ask(ntconsole.Question{Text: "Delete?"})
	select {
	case <-c.Log.Changed():
	default:
		t.Error("asking does not wake the program")
	}
	start := time.Now()
	c.Screen()
	select {
	case <-c.Log.Changed():
		if d := time.Since(start); d < 350*time.Millisecond {
			t.Errorf("woken after %v", d)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("not woken")
	}
	if s := c.Screen(); s.Prompt[0].Role != ntconsole.RoleAccent {
		t.Errorf("the answers are still closed: %v", s.Prompt)
	}
}

// A search hidden by browsing ends at the first key typed, also when a question
// has gone since the frame and nothing has been drawn after it.
func TestSearchEndsAfterAGoneQuestion(t *testing.T) {
	askAtSizes(t, func(t *testing.T, a *asker, _ []*Block) {
		enter(a.Console, "/build")
		press(a.Console, "ctrl+r", "b")
		gone := a.askLive("Delete?", "")
		a.ready()
		gone()
		press(a.Console, "alt+up", "x")
		if got := rows(a.Console)[a.h-1]; got != "> x" {
			t.Errorf("the prompt's row is %q, want %q", got, "> x")
		}
	})
}

// Nothing but a frame counts as showing it, so that no key pressed while the
// console is hidden answers it.
func TestSetOpenDoesNotDrawIt(t *testing.T) {
	for name, do := range map[string]func(a *asker, bs []*Block, s ntconsole.Screen){
		"SetOpen":   func(a *asker, bs []*Block, _ ntconsole.Screen) { a.SetOpen(bs[0], true) },
		"SetDetail": func(a *asker, _ []*Block, _ ntconsole.Screen) { a.SetDetail(Verbose) },
		"asking what is so": func(a *asker, bs []*Block, _ ntconsole.Screen) {
			a.Busy()
			a.Browse()
			a.Marked()
			a.Popup()
			a.IsOpen(bs[0])
		},
		"keys": func(a *asker, _ []*Block, _ ntconsole.Screen) {
			press(a.Console, "pgup", "ctrl+t", "shift+down", "x", "alt+up", "esc")
		},
		"browsing": func(a *asker, _ []*Block, _ ntconsole.Screen) { press(a.Console, "x") },
		"mouse": func(a *asker, _ []*Block, s ntconsole.Screen) {
			for _, act := range []ntconsole.MouseAction{ntconsole.MousePress, ntconsole.MouseRelease, ntconsole.MouseWheelUp, ntconsole.MousePress, ntconsole.MouseDrag, ntconsole.MouseRelease} {
				a.wait(1000)
				a.Mouse(ntconsole.Mouse{Action: act, X: 5, Y: 2, Time: a.now}, s, a.w, a.h, nil)
			}
		},
		"output": func(a *asker, _ []*Block, _ ntconsole.Screen) {
			a.Feed.Add(Info{Title: "x", Open: true})
			a.Run("/clear")
		},
	} {
		askAtSizes(t, func(t *testing.T, a *asker, bs []*Block) {
			if name == "browsing" {
				press(a.Console, "ctrl+r", "ctrl+o") // over a search
			}
			s := a.Screen()
			a.ask("Delete?", "")
			do(a, bs, s)
			a.wait(500)
			press(a.Console, "n", "y")
			a.wantGot(t, name+", before a frame")
			do(a, bs, s)
			a.wait(500)
			a.Screen()
			press(a.Console, "n", "y")
			a.wantGot(t, name+", as it shows")
			a.wait(400)
			press(a.Console, "y")
			a.wantGot(t, name+", 400 ms later", "yes")
		})
	}
}

func TestAskFromACommand(t *testing.T) {
	askAtSizes(t, func(t *testing.T, a *asker, bs []*Block) {
		var done func(b *Block)
		command(t, a.Console, "stop", func(ctx *ntconsole.Ctx) error {
			b, _ := a.Marked()
			ctx.Ask(ntconsole.Question{Text: "Stop it?", Done: func(string) error {
				if _, ok := a.Marked(); ok {
					t.Error("still marked after the line has run")
				}
				done(b)
				return nil
			}})
			a.SetOpen(bs[0], true) // with the menu it was entered from still open
			return nil
		})
		stop := func() {
			t.Helper()
			press(a.Console, "ctrl+o", "up")
			enter(a.Console, "/stop")
			a.wantAsking(t, "/stop", "Stop it?")
			a.ready()
			press(a.Console, "y")
			a.wantAsking(t, "answered", "")
		}
		done = func(b *Block) { b.Update(func(i *Info) { i.State, i.Note = Skipped, "stopped" }) }
		press(a.Console, "ctrl+o", "up")
		if b, _ := a.Marked(); b != bs[1] {
			t.Fatal("the second block is not marked")
		}
		press(a.Console, "esc")
		stop()
		for i, b := range bs {
			if stopped := b.Info().Note == "stopped"; stopped != (i == 1) {
				t.Errorf("block %d: stopped %v", i, stopped)
			}
		}

		done = func(*Block) {
			addLines(a.Feed.Add(Info{Title: "log", Open: true}), 9)
		}
		press(a.Console, "ctrl+home")
		stop()
		wantFollowing(t, a.Console, true)
		if got := rows(a.Console)[a.h-2]; got != "  log line 8" {
			t.Errorf("the last row is %q", got)
		}
	})
}

// Done runs with the prompt as it will be: a menu that was open over the line
// is open again, and what is opened there is in view above it.
func TestOpenFromDone(t *testing.T) {
	for _, body := range []string{"", files40} {
		var want []string
		for _, asked := range []bool{false, true} {
			a := newAsker(t, 40, 14)
			bs := steps(a.Console, 30, 5)
			typeText(a.Console, "/")
			if n, _ := a.Popup(); n < 3 {
				t.Fatalf("a menu of %d rows", n)
			}
			if asked {
				a.Ask(ntconsole.Question{Text: "Open?", Body: body, Done: func(string) error {
					a.SetOpen(bs[10], true)
					return nil
				}})
				a.Screen()
				press(a.Console, "ctrl+c")
			} else {
				a.Log.Add(ntconsole.KindInfo, "Open? no answer")
				a.SetOpen(bs[10], true)
			}
			if got := rows(a.Console); !asked {
				want = got
			} else if !slices.Equal(got, want) {
				t.Errorf("opened by Done:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
			}
		}
	}
}

// What a command opens after it has asked is in view above the question.
func TestOpenUnderAQuestion(t *testing.T) {
	a := newAsker(t, 40, 12)
	bs := steps(a.Console, 4, 5) // which all fit, but not with the question
	command(t, a.Console, "open", func(ctx *ntconsole.Ctx) error {
		ctx.Ask(a.question("Delete?", "a.txt\nb.txt"))
		a.SetOpen(bs[0], true)
		return nil
	})
	enter(a.Console, "/open")
	got := strings.Join(rows(a.Console), "\n")
	for _, want := range []string{"▾ step 0\n  step 0 line 0\n", "\n  step 0 line 4\n", "\nDelete?\n│ a.txt\n│ b.txt\n" + answers} {
		if !strings.Contains(got, want) {
			t.Errorf("%q is not in view:\n%s", want, got)
		}
	}
}

func TestAskConsoleKeys(t *testing.T) {
	askAtSizes(t, func(t *testing.T, a *asker, bs []*Block) {
		a.ask("Delete?", "")
		a.Screen()
		a.wait(300)
		// Those that are not for the question do not start its time again.
		if press(a.Console, "ctrl+x") {
			t.Error("a reserved key was not returned to the program")
		}
		press(a.Console, "ctrl+t")
		if a.Detail() != Verbose {
			t.Error("ctrl+t does not change the detail")
		}
		p := newPointer(t, a.Console)
		at := rowOf(a.Console, "compile maps")
		drag := func() {
			t.Helper()
			p.press(4, at)
			p.drag(10, at)
			if !a.HasSelection() {
				t.Fatal("nothing is selected")
			}
		}
		drag()
		press(a.Console, "esc")
		if a.HasSelection() {
			t.Error("esc left the selection")
		}
		drag()
		press(a.Console, "ctrl+c")
		wantCopy(t, a.Console, "compile")
		if a.HasSelection() {
			t.Error("ctrl+c left the selection")
		}
		a.wantAsking(t, "the console's keys", "Delete?")
		a.wait(100)
		press(a.Console, "y")
		a.wantGot(t, "400 ms after the first frame", "yes")

		a.ask("Delete?", "")
		a.ready()
		for _, k := range []ntconsole.Key{{Code: ntconsole.KeyEnter}, {Text: "y", Paste: true}, {Code: 'y', Text: "y", Repeat: true}, {Code: 'o', Mod: ntconsole.ModCtrl}} {
			if !a.Update(k) {
				t.Errorf("%v was returned to the program", k)
			}
			a.wait(400)
		}
		a.wantGot(t, "keys that do not answer", "yes")
		if !a.Busy() || a.Editor.Value() != "" {
			t.Errorf("busy %v, typed %q", a.Busy(), a.Editor.Value())
		}
		press(a.Console, "esc")
		a.wantGot(t, "esc", "yes", "no")
		if a.Busy() {
			t.Error("still busy after the answer")
		}
	})
}

// The key that ended a question does nothing more while it is held down, also
// where it is a key of the blocks.
func TestAHeldKeyDoesNothingAfterItsAnswer(t *testing.T) {
	askAtSizes(t, func(t *testing.T, a *asker, _ []*Block) {
		for _, name := range []string{"y", "esc", "ctrl+c", "ctrl+o"} {
			press(a.Console, "ctrl+o", "up")
			marked, _ := a.Marked()
			q := a.question("Delete?", "")
			q.Answers = ntconsole.Actions{{ID: "yes", Keys: []string{"y"}}, {ID: "look", Keys: []string{"ctrl+o"}}}
			a.Ask(q)
			a.ready()
			press(a.Console, name)
			a.wantAsking(t, name, "")
			want := rows(a.Console)
			k := key(name)
			k.Repeat = true
			for range 5 {
				if !a.Update(k) {
					t.Errorf("%s: a repeat was returned to the program", name)
				}
			}
			if got := rows(a.Console); !slices.Equal(got, want) {
				t.Errorf("%s: its repeats made\n%s\nof\n%s", name, strings.Join(got, "\n"), strings.Join(want, "\n"))
			}
			if b, ok := a.Marked(); b != marked || !ok {
				t.Errorf("%s: its repeats ended the mark", name)
			}
			if press(a.Console, "esc"); a.Busy() { // pressed again it is a key as always
				t.Errorf("%s: esc does not drop the mark", name)
			}
		}
	})
}

func TestUndrawnQuestion(t *testing.T) {
	for name, c := range map[string]struct {
		w, h int
		draw bool
		row  string
	}{
		"never drawn":     {40, 8, false, answers},
		"without SetSize": {0, 0, true, "no size: call SetSize · " + answers},
		"one row high":    {60, 1, true, "no room to show it · " + answers},
	} {
		a := newAsker(t, c.w, c.h)
		steps(a.Console, 3, 1)
		a.ask("Delete?", "")
		for range 3 {
			if c.draw {
				a.Screen()
			}
			a.wait(1000)
			press(a.Console, "y", "n", "esc", "enter", "pgdown", "alt+up", "ctrl+t")
			a.wantGot(t, name)
			a.wantAsking(t, name, "Delete?")
		}
		press(a.Console, "ctrl+c")
		a.wantGot(t, name+", ctrl+c", "")
		a.wantAsking(t, name+", ctrl+c", "")
		a.ask("Delete?", "")
		if got := strings.TrimRight(a.Screen().Prompt.Text(), " "); got != c.row {
			t.Errorf("%s: the prompt's row is %q, want %q", name, got, c.row)
		}
	}
}

// A key pressed for a question that has gone since the frame is not for the
// line being typed, or for the program, which may quit on ctrl+c.
func TestKeyForAGoneQuestion(t *testing.T) {
	for _, k := range []string{"y", "enter", "ctrl+c"} {
		a := newAsker(t, 40, 8)
		typeText(a.Console, "half")
		gone := a.askLive("Delete?", "")
		a.ready()
		gone()
		if !press(a.Console, k) {
			t.Errorf("%s was returned to the program", k)
		}
		if got := a.Editor.Value(); got != "half" || len(a.Log.Entries()) > 0 {
			t.Errorf("%s: the line is %q, with %d lines logged", k, got, len(a.Log.Entries()))
		}
		a.wantGot(t, "gone")
	}
}

func TestAskQueue(t *testing.T) {
	askAtSizes(t, func(t *testing.T, a *asker, _ []*Block) {
		a.ask("one?", "")
		gone := a.askLive("two?", "")
		a.ask("three?", files40)
		a.ready()
		gone()
		press(a.Console, "y", "y", "y") // too many must not answer the next
		a.wantGot(t, "one?", "yes")
		a.wantAsking(t, "after the first", "three?")
		a.ready()
		press(a.Console, "y")
		a.wantGot(t, "not read to its end", "yes")
		press(a.Console, "ctrl+end")
		a.ready()
		press(a.Console, "n")
		a.wantGot(t, "three?", "yes", "no")
		a.wantAsking(t, "after the last", "")
	})
}

// Over a log without blocks, a question is drawn, scrolled and answered as in
// the plain console, and leaves the log where it does there.
func TestAskAsThePlainConsole(t *testing.T) {
	for _, size := range [][2]int{{40, 8}, {80, 30}, {40, 2}, {40, 1}, {12, 5}} {
		w, h := size[0], size[1]
		a := newAsker(t, w, h)
		m, err := ntconsole.New(ntconsole.Options{Prompt: "> ", Slash: true, Now: func() time.Time { return a.now }})
		if err != nil {
			t.Fatal(err)
		}
		m.SetSize(w, h, nil)
		log := func(s string) {
			a.Log.Add(ntconsole.KindOutput, s)
			m.Log.Add(ntconsole.KindOutput, s)
		}
		for i := range 60 {
			log(fmt.Sprintf("line %d %s", i, strings.Repeat("word ", i%7)))
		}
		var got []string
		live := true
		rng := rand.New(rand.NewPCG(5, 6))
		for i := range 1000 {
			what := []string{"pgup", "pgdown", "shift+up", "shift+down", "ctrl+home", "ctrl+end", "wheel up", "wheel down", "x", "y", "n", "esc", "ask", "gone", "output", "wait"}[rng.IntN(16)]
			switch what {
			case "ask":
				body := []string{"", "a.txt\nb.txt", files40}[rng.IntN(3)]
				live = true
				a.Ask(ntconsole.Question{Text: "Delete?", Body: body, Live: func() bool { return live }, Done: func(s string) error {
					a.got = append(a.got, s)
					return nil
				}})
				m.Ask(ntconsole.Question{Text: "Delete?", Body: body, Live: func() bool { return live }, Done: func(s string) error {
					got = append(got, s)
					return nil
				}})
			case "gone":
				live = false
			case "output":
				log(fmt.Sprint("output ", i))
			case "wait":
				a.wait(400)
			case "wheel up", "wheel down":
				a.wheel(a.Screen(), what == "wheel up")
				ev := ntconsole.Mouse{Action: ntconsole.MouseWheelDown}
				if what == "wheel up" {
					ev.Action = ntconsole.MouseWheelUp
				}
				m.Mouse(ev, m.Screen(), w, h, nil)
			default:
				if used, want := press(a.Console, what), m.Update(key(what)); used != want {
					t.Fatalf("%d×%d step %d, %s: used %v, want %v", w, h, i, what, used, want)
				}
			}
			if got, want := rows(a.Console), rowsOf(m.Screen(), w, h); !slices.Equal(got, want) {
				t.Fatalf("%d×%d step %d, %s:\n%s\nwant:\n%s", w, h, i, what, strings.Join(got, "\n"), strings.Join(want, "\n"))
			}
			if !slices.Equal(a.got, got) {
				t.Fatalf("%d×%d step %d, %s: answered %q, want %q", w, h, i, what, a.got, got)
			}
		}
		if h > 1 && len(got) < 10 {
			t.Errorf("%d×%d: only %d answers", w, h, len(got))
		}
	}
}
