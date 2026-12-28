// Copyright (c) 2026 Neomantra Corp.

package ntconsole

import (
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"
)

// asker is a Model with a clock the test moves. got is what Done was given.
type asker struct {
	*Model
	w, h  int
	frame *Frame
	now   time.Time
	got   []string
}

func newAsker(t *testing.T, w, h int, f *Frame) *asker {
	t.Helper()
	a := &asker{w: w, h: h, frame: f, now: t0}
	m, err := New(Options{
		Prompt: "> ", Slash: true,
		Reserved: Actions{{ID: "quit", Keys: []string{"ctrl+x"}}},
		Now:      func() time.Time { return a.now },
	})
	if err != nil {
		t.Fatal(err)
	}
	a.Model = m
	a.SetSize(w, h, f)
	return a
}

// ask asks with the default answers.
func (a *asker) ask(text, body string) { a.Ask(a.question(text, body)) }

func (a *asker) question(text, body string) Question {
	return Question{Text: text, Body: body, Done: func(answer string) error {
		a.got = append(a.got, answer)
		return nil
	}}
}

// draw returns the rows of a frame.
func (a *asker) draw() []string {
	var rows []string
	for _, l := range LayoutFramed(a.Screen(), a.w, a.h, a.frame) {
		rows = append(rows, l.Text())
	}
	return rows
}

func (a *asker) wait(ms int) { a.now = a.now.Add(time.Duration(ms) * time.Millisecond) }

// ready draws the question and lets its 400 ms pass.
func (a *asker) ready() {
	a.draw()
	a.wait(400)
}

func (a *asker) typed(s string) bool {
	var used bool
	for _, r := range s {
		used = a.Update(Key{Code: r, Text: string(r)})
	}
	return used
}

// typedAt is s typed at a key each ms milliseconds, with a frame after each.
func (a *asker) typedAt(ms int, s string) {
	for _, r := range s {
		a.wait(ms)
		a.typed(string(r))
		a.draw()
	}
}

// open reports whether the answers are drawn as they are once one can be given.
func (a *asker) open() bool {
	return slices.ContainsFunc(a.Screen().Prompt, func(sp Span) bool { return sp.Role != RoleMuted })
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

// logged is the log as "kind:text".
func (a *asker) logged() []string {
	var out []string
	for _, e := range a.Log.Entries() {
		out = append(out, e.Kind.String()+":"+e.Text)
	}
	return out
}

// It can be answered from the moment its last row has been drawn, and not before.
func TestNoAnswerUntilAllOfItWasDrawn(t *testing.T) {
	long := strings.Repeat("some words ", 90) + "END"
	files := strings.Repeat("a file\n", 40) + "END"
	for _, size := range [][2]int{{80, 24}, {80, 6}, {40, 8}, {12, 5}} {
		for _, f := range []*Frame{nil, {}} {
			for _, q := range [][2]string{{"Delete it? END", ""}, {long, ""}, {"Delete?", files}} {
				for name, meanwhile := range map[string]func(a *asker, i int){
					"nothing": func(*asker, int) {},
					"output":  func(a *asker, i int) { a.Log.Add(KindOutput, fmt.Sprint("line ", i)) },
					"cleared": func(a *asker, _ int) { a.Run("/clear") },
					"scrolled back": func(a *asker, i int) {
						if _, following := a.Log.Lines(); following && len(a.got) == 0 {
							t.Fatalf("%v, step %d: the log is not scrolled back", size, i)
						}
					},
					"resized": func(a *asker, i int) { a.h = size[1] + i%2; a.SetSize(a.w, a.h, f) },
					"narrowed": func(a *asker, i int) { // a few times: each goes back to its start
						if i < 4 {
							a.w = size[0] - i%2
							a.SetSize(a.w, a.h, f)
						}
					},
				} {
					a := newAsker(t, size[0], size[1], f)
					if name == "scrolled back" {
						a.Log.Add(KindOutput, strings.Join(numberedLines(99), "\n"))
						a.Log.ScrollBy(-50)
					}
					a.ask(q[0], q[1])
					seen := false
					for i := 0; len(a.got) == 0; i++ {
						if i == 500 {
							t.Fatalf("%v %s: it can never be answered", size, name)
						}
						seen = seen || strings.Contains(strings.Join(a.draw(), "\n"), "END")
						a.wait(500)
						a.Update(Key{Code: 'y', Text: "y"})
						if answered := len(a.got) > 0; answered != seen {
							t.Fatalf("%v %s, step %d: answered %v, its end drawn %v", size, name, i, answered, seen)
						}
						meanwhile(a, i)
						a.Update(Key{Code: KeyDown, Mod: ModShift})
					}
				}
			}
		}
	}
}

func TestEarlyKeysDoNotAnswer(t *testing.T) {
	y := Key{Code: 'y', Text: "y"}
	a := newAsker(t, 40, 8, nil)
	a.ask("Delete?", "")
	a.draw()
	for range 20 { // a key held down, in a terminal that does not say so
		a.wait(30)
		a.Update(y)
	}
	a.wait(399)
	a.Update(y)
	a.wait(200)
	a.Update(Key{Code: KeyPgUp}) // scrolling does not start the time again
	a.wait(200)
	a.Update(Key{Code: 'y', Text: "y", Repeat: true}) // but this does
	a.wait(399)
	if len(a.got) != 0 {
		t.Fatalf("answered %q too soon", a.got)
	}
	a.wait(1)
	a.Update(y)
	if !slices.Equal(a.got, []string{"yes"}) {
		t.Fatalf("got %q", a.got)
	}
}

// A line typed without a pause answers nothing, however long the question has
// shown, if it does not begin with an answer's key.
func TestTypingDoesNotAnswer(t *testing.T) {
	for _, line := range []string{"try again", "why is that", "only the lamp", "/play"} {
		a := newAsker(t, 60, 10, nil)
		a.ask("Delete?", "")
		a.draw()
		a.wait(10_000) // another part of the program has the keys
		a.typedAt(80, line)
		a.wantGot(t, line)
		a.wantAsking(t, line, "Delete?")
		if a.Editor.Value() != "" {
			t.Errorf("%s: typed %q", line, a.Editor.Value())
		}
		a.wait(400)
		a.typed("y")
		a.wantGot(t, line+", and y after a pause", "yes")
	}
}

// Every key that comes to the question and does nothing starts its time again,
// also when that was over, and the answers are closed until it is.
func TestAKeyThatIsNoAnswerStartsTheWaitAgain(t *testing.T) {
	y := Key{Code: 'y', Text: "y"}
	files := strings.Repeat("a file\n", 40)
	for _, c := range []struct {
		name string
		body string
		key  Key
	}{
		{"x", "", Key{Code: 'x', Text: "x"}},
		{"enter", "", Key{Code: KeyEnter}},
		{"up", "", Key{Code: KeyUp}},
		{"ctrl+y", "", Key{Code: 'y', Mod: ModCtrl}},
		{"a paste", "", Key{Text: "y", Paste: true}},
		{"y repeating", "", Key{Code: 'y', Text: "y", Repeat: true}},
		{"esc repeating", "", Key{Code: KeyEsc, Repeat: true}},
		{"ctrl+c repeating", "", Key{Code: 'c', Mod: ModCtrl, Repeat: true}},
		{"the key of a disabled answer", "", Key{Code: 'a', Text: "a"}},
		{"y, before its end shows", files, y},
	} {
		a := newAsker(t, 40, 8, nil)
		q := a.question("Delete?", c.body)
		q.Answers = append(slices.Clone(defaultAnswers), Action{ID: "always", Keys: []string{"a"}, Disabled: "not now"})
		a.Ask(q)
		a.ready()
		if c.body == "" && !a.open() {
			t.Fatalf("%s: the answers are not open after 400 ms", c.name)
		}
		a.wait(5000)
		a.Update(c.key)
		a.wantGot(t, c.name)
		a.Update(Key{Code: KeyEnd, Mod: ModCtrl}) // scrolling is no such key
		if a.open() {
			t.Errorf("%s: the answers are still open", c.name)
		}
		a.wait(399)
		if a.open() {
			t.Errorf("%s: the answers are open after 399 ms", c.name)
		}
		a.wait(1)
		if !a.open() {
			t.Errorf("%s: the answers are not open after 400 ms more", c.name)
		}
		a.Update(y)
		a.wantGot(t, c.name+", and y 400 ms later", "yes")
	}
}

// A console that has had no size, as one that was hidden, has shown nothing yet
// when it has one again. What was read stays read.
func TestAskedWhileHidden(t *testing.T) {
	for name, body := range map[string]string{"short": "", "read to its end": strings.Repeat("a file\n", 40)} {
		for _, f := range []*Frame{nil, {}} {
			a := newAsker(t, 40, 8, f)
			a.ask("Delete?", body)
			a.ready()
			a.Update(Key{Code: KeyEnd, Mod: ModCtrl})
			if !a.open() {
				t.Fatalf("%s: the answers are not open", name)
			}
			a.SetSize(0, 0, nil)
			a.wait(600_000)
			a.SetSize(a.w, a.h, f)
			a.typed("y")
			a.wantGot(t, name+", before a frame")
			if a.askWake != nil {
				t.Errorf("%s: a timer runs before it shows again", name)
			}
			if a.open() {
				t.Errorf("%s: the answers are open in the first frame", name)
			}
			if a.askWake == nil {
				t.Errorf("%s: no timer runs", name)
			}
			a.wait(10)
			a.typed("y")
			a.wantGot(t, name+", 10 ms after it shows again")
			a.wait(400)
			a.typed("y")
			a.wantGot(t, name+", 400 ms later", "yes")
		}
	}

	// A size that only changes is another matter.
	a := newAsker(t, 40, 8, nil)
	a.ask("Delete?", "")
	a.ready()
	a.SetSize(50, 9, nil)
	a.typed("y")
	a.wantGot(t, "resized", "yes")
}

// Keys that are not for the question do not start its time again, while it runs
// or when it is over.
func TestKeysThatAreNotForTheQuestion(t *testing.T) {
	for _, after := range []int{300, 400} {
		t.Run(fmt.Sprint(after, " ms"), func(t *testing.T) { testKeysThatAreNotForTheQuestion(t, after) })
	}
}

func testKeysThatAreNotForTheQuestion(t *testing.T, after int) {
	a := newAsker(t, 40, 8, nil)
	a.Log.Add(KindOutput, "some text")
	a.ask("Delete?", "")
	drag := func() {
		t.Helper()
		for _, ev := range []Mouse{{Action: MousePress, X: 0, Y: 5}, {Action: MouseDrag, X: 3, Y: 5}} {
			ev.Time = a.now
			a.Mouse(ev, a.Screen(), a.w, a.h, nil)
		}
		if !a.HasSelection() {
			t.Fatal("nothing is selected")
		}
	}
	a.draw()
	a.wait(after)
	a.Update(Key{Code: 'x', Mod: ModCtrl}) // reserved
	drag()
	a.Update(Key{Code: KeyEsc})
	drag()
	a.Update(Key{Code: 'c', Mod: ModCtrl})
	a.Update(Key{Code: KeyDown, Mod: ModShift})
	a.Update(Key{}) // shift by itself, which some terminals report
	a.wait(400 - after)
	a.typed("Y")
	a.wantGot(t, "400 ms after the first frame", "yes")
}

func TestAskKeys(t *testing.T) {
	esc, ctrlC := Key{Code: KeyEsc}, Key{Code: 'c', Mod: ModCtrl}
	small := Actions{{ID: "small", Keys: []string{"a"}}, {ID: "big", Keys: []string{"A"}}}
	const nothing = "nothing"
	for _, c := range []struct {
		name    string
		answers Actions
		key     Key
		want    string
	}{
		{"y", nil, Key{Code: 'y', Text: "y"}, "yes"},
		{"Y", nil, Key{Code: 'Y', Text: "Y"}, "yes"},
		{"shift+y", nil, Key{Code: 'y', Mod: ModShift}, "yes"},
		{"shift+y with its text", nil, Key{Code: 'y', Text: "Y", Mod: ModShift}, "yes"},
		{"n", nil, Key{Code: 'n', Text: "n"}, "no"},
		{"esc", nil, esc, "no"},
		{"ctrl+c", nil, ctrlC, ""},
		{"enter", nil, Key{Code: KeyEnter}, nothing},
		{"space", nil, Key{Code: ' ', Text: " "}, nothing},
		{"tab", nil, Key{Code: KeyTab}, nothing},
		{"up", nil, Key{Code: KeyUp}, nothing},
		{"x", nil, Key{Code: 'x', Text: "x"}, nothing},
		{"alt+y", nil, Key{Code: 'y', Mod: ModAlt}, nothing},
		{"ctrl+y", nil, Key{Code: 'y', Mod: ModCtrl}, nothing},
		{"a paste", nil, Key{Text: "y", Paste: true}, nothing},
		{"several characters at once", nil, Key{Code: 'y', Text: "yes, all"}, nothing},
		{"text that spells esc", nil, Key{Text: "esc"}, nothing},
		{"text that spells enter", Actions{{ID: "go", Keys: []string{"enter"}}}, Key{Text: "enter"}, nothing},
		{"one character of two runes", Actions{{ID: "go", Keys: []string{"e\u0301"}}}, Key{Code: 'e', Text: "e\u0301"}, "go"},
		{"y repeating", nil, Key{Code: 'y', Text: "y", Repeat: true}, nothing},
		{"esc repeating", nil, Key{Code: KeyEsc, Repeat: true}, nothing},
		{"ctrl+c repeating", nil, Key{Code: 'c', Mod: ModCtrl, Repeat: true}, nothing},
		{"a, both its own", small, Key{Code: 'a', Text: "a"}, "small"},
		{"A, both its own", small, Key{Code: 'A', Text: "A"}, "big"},
		{"shift+a, both its own", small, Key{Code: 'a', Mod: ModShift}, "big"},
		{"esc, no answer's", small, esc, ""},
		{"enter, an answer's", Actions{{ID: "go", Keys: []string{"enter"}}}, Key{Code: KeyEnter}, "go"},
		{"esc, no answers", Actions{}, esc, ""},
	} {
		a := newAsker(t, 40, 8, nil)
		q := a.question("Delete?", "")
		q.Answers = c.answers
		a.Ask(q)
		a.ready()
		if !a.Update(c.key) {
			t.Errorf("%s was returned to the program", c.name)
		}
		if c.want == nothing {
			a.wantGot(t, c.name)
			a.wantAsking(t, c.name, "Delete?")
			if len(a.logged()) > 0 || a.Editor.Value() != "" {
				t.Errorf("%s: logged %q, typed %q", c.name, a.logged(), a.Editor.Value())
			}
			continue
		}
		a.wantGot(t, c.name, c.want)
		a.wantAsking(t, c.name, "")
	}

	a := newAsker(t, 40, 8, nil)
	a.ask("Delete?", "")
	a.ready()
	if a.Update(Key{Code: 'x', Mod: ModCtrl}) {
		t.Error("a reserved key was not returned to the program")
	}
	a.wantAsking(t, "a reserved key", "Delete?")
}

// Esc does not wait for the end of a long question, but it does for the time.
func TestAskEscBeforeTheEnd(t *testing.T) {
	a := newAsker(t, 40, 8, nil)
	a.ask("Delete?", strings.Repeat("a file\n", 40))
	a.draw()
	a.wait(399)
	a.Update(Key{Code: KeyEsc})
	a.wantGot(t, "too soon")
	a.wait(400)
	a.typed("yn")
	a.wantGot(t, "before its end")
	a.wait(400)
	a.Update(Key{Code: KeyEsc})
	a.wantGot(t, "esc", "no")
}

// The key that ended a question does nothing more while it is held down: it would
// be typed, run the line or make the program quit.
func TestAHeldKeyDoesNothingAfterItsAnswer(t *testing.T) {
	enter := Actions{{ID: "go", Keys: []string{"enter"}}}
	y, ctrlC := Key{Code: 'y', Text: "y"}, Key{Code: 'c', Mod: ModCtrl}
	for _, c := range []struct {
		name    string
		answers Actions
		key     Key
		repeat  Key
	}{
		{"y", nil, y, y},
		{"Y, and shift let go", nil, Key{Code: 'Y', Text: "Y"}, y},
		{"esc", nil, Key{Code: KeyEsc}, Key{Code: KeyEsc}},
		{"ctrl+c", nil, ctrlC, ctrlC},
		{"ctrl+c, and ctrl let go", nil, ctrlC, Key{Code: 'c', Text: "c"}},
		{"enter", enter, Key{Code: KeyEnter}, Key{Code: KeyEnter}},
	} {
		a := newAsker(t, 40, 12, nil)
		a.typed("/")
		q := a.question("Delete?", "")
		q.Answers = c.answers
		a.Ask(q)
		a.ready()
		a.Update(c.key)
		a.wantAsking(t, c.name, "")
		before, logged := a.draw(), a.logged()
		c.repeat.Repeat = true
		for i := range 5 {
			if i == 3 {
				a.Update(Key{}) // shift by itself is no other key
			}
			if !a.Update(c.repeat) {
				t.Errorf("%s: a repeat was returned to the program", c.name)
			}
		}
		if after := a.draw(); !slices.Equal(after, before) || !slices.Equal(a.logged(), logged) {
			t.Errorf("%s: its repeats made %q of %q", c.name, after, before)
		}
	}
}

func TestAHeldKeyWorksWhenPressedAgain(t *testing.T) {
	y := Key{Code: 'y', Text: "y"}
	held := y
	held.Repeat = true
	answered := func() *asker {
		a := newAsker(t, 40, 8, nil)
		a.ask("Delete?", "")
		a.ready()
		a.Update(y)
		a.Update(held)
		return a
	}
	want := func(what string, a *asker, text string) {
		t.Helper()
		if got := a.Editor.Value(); got != text {
			t.Errorf("%s: typed %q, want %q", what, got, text)
		}
	}
	a := answered()
	a.Update(y)
	a.Update(held)
	want("pressed again and held", a, "yy")

	a = answered()
	a.typed("x")
	a.Update(held)
	want("after another key", a, "xy")

	a = answered()
	a.Update(Key{Code: 'x', Text: "x", Repeat: true})
	want("another key repeating", a, "x")

	a = answered()
	a.Update(Key{Text: "pasted ", Paste: true})
	a.Update(held)
	want("after a paste", a, "pasted y")

	a = answered()
	if a.Update(Key{Code: 'x', Mod: ModCtrl}) {
		t.Error("a reserved key was not returned to the program")
	}

	ctrlC := Key{Code: 'c', Mod: ModCtrl}
	a = newAsker(t, 40, 8, nil)
	a.ask("Delete?", "")
	a.Update(ctrlC)
	if a.Update(ctrlC) {
		t.Error("ctrl+c pressed again on an empty line was not returned to the program")
	}
}

// The next question sees that a key is held down, and waits until it is not.
func TestAHeldKeyAndTheNextQuestion(t *testing.T) {
	y := Key{Code: 'y', Text: "y"}
	held := y
	held.Repeat = true
	a := newAsker(t, 40, 8, nil)
	a.ask("one?", "")
	a.ask("two?", "")
	a.ready()
	a.Update(y)
	for range 30 {
		a.draw()
		a.wait(33)
		a.Update(held)
	}
	a.wait(100)
	a.Update(y)
	a.wantGot(t, "y let go and pressed again", "yes")
	a.wait(400)
	a.Update(y)
	a.wantGot(t, "after a pause", "yes", "yes")
}

func TestAskSelectionFirst(t *testing.T) {
	a := newAsker(t, 40, 10, nil)
	a.Log.Add(KindOutput, "one two\nthree four")
	a.ask("Delete?", "a.txt\nb.txt")
	a.ready()
	drag := func() {
		t.Helper()
		y := slices.Index(a.draw(), "three four")
		if y < 0 {
			t.Fatalf("the log does not show: %q", a.draw())
		}
		for _, ev := range []Mouse{{Action: MousePress, X: 0, Y: y}, {Action: MouseDrag, X: 4, Y: y}} {
			a.wait(1000)
			ev.Time = a.now
			a.Mouse(ev, a.Screen(), a.w, a.h, nil)
		}
		if text, _ := a.Selection(); text != "three" {
			t.Fatalf("selected %q", text)
		}
	}
	drag()
	a.Update(Key{Code: KeyEsc})
	if a.HasSelection() {
		t.Error("esc left the selection")
	}
	a.wantAsking(t, "esc", "Delete?")
	drag()
	a.Update(Key{Code: 'c', Mod: ModCtrl})
	if text, ok := a.TakeCopy(); a.HasSelection() || !ok || text != "three" {
		t.Errorf("ctrl+c copied %q, %v", text, ok)
	}
	a.wantAsking(t, "ctrl+c", "Delete?")
	a.wantGot(t, "both")
}

func TestDisabledAnswer(t *testing.T) {
	a := newAsker(t, 60, 8, nil)
	q := a.question("Delete?", "")
	q.Answers = Actions{
		{ID: "yes", Keys: []string{"y"}, Label: "yes"},
		{ID: "always", Keys: []string{"a", "esc"}, Label: "always", Disabled: "not now"},
		{ID: "never", Label: "it has no key"},
	}
	a.Ask(q)
	a.ready()
	if got := a.Screen().Prompt.Text(); got != "y yes " {
		t.Errorf("the prompt's row is %q", got)
	}
	a.typed("a")
	a.wantGot(t, "a")
	a.wait(400)
	a.Update(Key{Code: KeyEsc}) // the answer that has it is not offered
	a.wantGot(t, "esc", "")
}

func TestUndrawnQuestion(t *testing.T) {
	for name, make := range map[string]func() *asker{
		"never drawn": func() *asker {
			a := newAsker(t, 40, 8, nil)
			a.ask("Delete?", "")
			return a
		},
		"without SetSize": func() *asker {
			a := newAsker(t, 0, 0, nil)
			a.w, a.h = 40, 8
			a.ask("Delete?", "")
			a.draw()
			a.wait(1000)
			a.draw()
			return a
		},
		"one row high": func() *asker {
			a := newAsker(t, 40, 1, nil)
			a.ask("Delete?", "")
			a.draw()
			a.wait(1000)
			a.draw()
			return a
		},
		"too narrow for a character of it": func() *asker {
			a := newAsker(t, 1, 8, nil)
			a.ask("Delete?", "日本")
			a.draw()
			a.wait(1000)
			a.draw()
			return a
		},
	} {
		a := make()
		a.wait(3600_000)
		for _, k := range []Key{{Code: 'y', Text: "y"}, {Code: 'n', Text: "n"}, {Code: KeyEsc}, {Code: KeyEnter}} {
			if !a.Update(k) {
				t.Errorf("%s: %v was returned to the program", name, k)
			}
		}
		a.wantGot(t, name)
		a.wantAsking(t, name, "Delete?")
		a.Update(Key{Code: 'c', Mod: ModCtrl})
		a.wantGot(t, name+", ctrl+c", "")
		a.wantAsking(t, name+", ctrl+c", "")
	}
}

func TestPopup(t *testing.T) {
	want := func(what string, a *asker, rows int, scrolls bool) {
		t.Helper()
		if r, s := a.Popup(); r != rows || s != scrolls {
			t.Errorf("%s: %d, %v; want %d, %v", what, r, s, rows, scrolls)
		}
	}
	a := newAsker(t, 40, 8, nil)
	want("nothing", a, 0, false)
	a.typed("/")
	s := a.Screen()
	title, list := listRegion(s, 40, 7)
	if title == nil || len(list) == 0 {
		t.Fatal("the menu is not open")
	}
	want("the menu", a, len(list)+1, false)

	a = newAsker(t, 40, 8, nil)
	a.ask("Delete?", "")
	want("a short question", a, 1, false)
	a.wait(500)
	a.draw()
	a.typed("y")
	a.wantGot(t, "Popup counted as showing it")

	a = newAsker(t, 40, 8, nil)
	a.ask("Delete?", strings.Repeat("a file\n", 40))
	want("a long question", a, 7, true)
	a.SetSize(0, 0, nil)
	want("no size", a, 0, false)
}

func TestAskRow(t *testing.T) {
	const waiting, below = "1 waiting · ", "pgdown 12 more · "
	const answers = "y yes · n no "
	files := strings.TrimSuffix(strings.Repeat("a file\n", 18), "\n") // 19 rows with the text, 12 more than fit
	for _, c := range []struct {
		name, body string
		w, h       int
		another    bool
		want       string
	}{
		{"all of it shows", "", 60, 8, false, answers},
		{"12 rows are below", files, 60, 8, false, below + answers},
		{"one more waits", "", 60, 8, true, waiting + answers},
		{"both", files, 60, 8, true, waiting + below + answers},
		{"no row of it fits", "", 60, 1, false, "no room to show it · " + answers},
		{"SetSize was not called", "", 0, 0, false, "no size: call SetSize · " + answers},
	} {
		a := newAsker(t, c.w, c.h, nil)
		a.ask("Delete?", c.body)
		if c.another {
			a.ask("And this?", "")
		}
		s := a.Screen()
		if got := s.Prompt.Text(); got != c.want || s.Cursor != len(got) {
			t.Errorf("%s: %q with the cursor at %d, want %q", c.name, got, s.Cursor, c.want)
		}
	}

	roles := func(s Screen) map[string]Role {
		m := map[string]Role{}
		for _, sp := range s.Prompt {
			m[strings.TrimSpace(sp.Text)] = sp.Role
		}
		return m
	}
	a := newAsker(t, 60, 8, nil)
	a.ask("Delete?", "")
	for _, at := range []int{0, 399} {
		a.wait(at)
		for _, sp := range a.Screen().Prompt {
			if sp.Role != RoleMuted {
				t.Errorf("after %d ms %q is in role %d", at, sp.Text, sp.Role)
			}
		}
	}
	a.wait(1)
	if r := roles(a.Screen()); r["y"] != RoleAccent || r["yes"] != RoleNormal || r["n"] != RoleAccent || r["no"] != RoleNormal {
		t.Errorf("after 400 ms the roles are %v", r)
	}
	// The frame that shows the end shows the answers open.
	a = newAsker(t, 60, 8, nil)
	a.ask("Delete?", files)
	a.ready()
	if r := roles(a.Screen()); r["y"] != RoleMuted {
		t.Errorf("before its end the roles are %v", r)
	}
	a.Update(Key{Code: KeyEnd, Mod: ModCtrl})
	if r := roles(a.Screen()); r["y"] != RoleAccent {
		t.Errorf("at its end the roles are %v", r)
	}
	// They stay open in a console too low to show it again.
	a.SetSize(60, 1, nil)
	if s := a.Screen(); s.Prompt.Text() != "no room to show it · "+answers || roles(s)["y"] != RoleAccent {
		t.Errorf("made low, the row is %v", s.Prompt)
	}
	if s := a.Screen(); s.Question[0][0].Role != RoleAccent || s.Question[1][0].Role != RoleNormal {
		t.Errorf("the text is in role %d and the body in %d", s.Question[0][0].Role, s.Question[1][0].Role)
	}
}

func TestAskScrolls(t *testing.T) {
	a := newAsker(t, 20, 6, nil)
	a.Log.Add(KindOutput, strings.Join(numberedLines(30), "\n"))
	var files []string
	for i := range 11 {
		files = append(files, fmt.Sprint("file ", i+1))
	}
	a.ask("Delete?", strings.Join(files, "\n"))
	// Scrolled before a frame has shown it, it still opens at its start.
	a.Update(Key{Code: KeyPgDown})
	first := func() string { return a.draw()[0] }
	want := func(what, row string) {
		t.Helper()
		if got := first(); got != row {
			t.Errorf("%s: the first row is %q, want %q", what, got, row)
		}
		if _, following := a.Log.Lines(); !following {
			t.Errorf("%s: the log scrolled", what)
		}
	}
	wheel := func(act MouseAction) {
		t.Helper()
		if !a.Mouse(Mouse{Action: act, X: 3, Y: 3}, a.Screen(), a.w, a.h, nil) {
			t.Error("the wheel was not used")
		}
	}
	want("opened", "Delete?")
	for _, c := range []struct {
		name string
		do   func()
		row  string
	}{
		{"pgdown", func() { mPress(a.Model, KeyPgDown, 0) }, "│ file 4"}, // 5 rows show, so a page is 4
		{"pgdown repeating", func() { a.Update(Key{Code: KeyPgDown, Repeat: true}) }, "│ file 7"},
		{"pgdown at its end", func() { mPress(a.Model, KeyPgDown, 0) }, "│ file 7"},
		{"pgup", func() { mPress(a.Model, KeyPgUp, 0) }, "│ file 3"},
		{"shift+down", func() { mPress(a.Model, KeyDown, ModShift) }, "│ file 4"},
		{"shift+up", func() { mPress(a.Model, KeyUp, ModShift) }, "│ file 3"},
		{"ctrl+end", func() { mPress(a.Model, KeyEnd, ModCtrl) }, "│ file 7"},
		{"the wheel, up", func() { wheel(MouseWheelUp) }, "│ file 4"},
		{"the wheel, down", func() { wheel(MouseWheelDown) }, "│ file 7"},
		{"ctrl+home", func() { mPress(a.Model, KeyHome, ModCtrl) }, "Delete?"},
	} {
		c.do()
		want(c.name, c.row)
	}
	mPress(a.Model, KeyDown, ModShift)
	a.h = 8
	a.SetSize(a.w, a.h, nil)
	want("higher", "│ file 1")
	a.w = 19
	a.SetSize(a.w, a.h, nil)
	want("narrower", "Delete?")
	a.w, a.h = 20, 6
	a.SetSize(a.w, a.h, nil)
	a.wantGot(t, "scrolling")

	// One that fits leaves the scrolling to the log.
	a.wait(400)
	a.typed("y")
	a.ask("Delete?", "")
	a.draw()
	mPress(a.Model, KeyPgUp, 0)
	if _, following := a.Log.Lines(); following {
		t.Error("pgup did not scroll the log")
	}
	mPress(a.Model, KeyEnd, ModCtrl)
	wheel(MouseWheelUp)
	if _, following := a.Log.Lines(); following {
		t.Error("the wheel did not scroll the log")
	}
	// The log's page leaves out the question's row, the marker's and one more.
	mPress(a.Model, KeyEnd, ModCtrl)
	mPress(a.Model, KeyPgUp, 0)
	if rows := a.draw(); rows[2] != "line 26" || rows[3] != moreBelow || rows[4] != "Delete?" {
		t.Errorf("a page up shows %q", rows)
	}

	for w := 5; w <= 80; w++ {
		a := newAsker(t, w, 9, nil)
		a.ask("Delete the level \"Two Rooms\" and 日本語?", strings.Join(files, "\n")+" "+strings.Repeat("long ", 30)+strings.Repeat("x", 90))
		a.ask("And this?", "")
		for range 2 {
			rows := LayoutFramed(a.Screen(), w, 9, nil)
			checkRows(t, rows, w, 9)
			if got := strings.TrimRight(rows[8].Text(), " "); !strings.HasSuffix(got, "no") {
				t.Errorf("at width %d the last row is %q", w, got)
			}
			mPress(a.Model, KeyPgDown, 0)
		}
	}
}

// Turned a notch a frame, the wheel passes no row that was not drawn.
func TestWheelShowsEveryRow(t *testing.T) {
	want := []string{"Delete?"}
	for i := range 11 {
		want = append(want, fmt.Sprint("row ", i+1))
	}
	for _, c := range []struct {
		w, h  int
		frame *Frame
	}{{40, 2, nil}, {40, 3, nil}, {40, 4, nil}, {40, 8, nil}, {12, 5, &Frame{}}} {
		a := newAsker(t, c.w, c.h, c.frame)
		a.ask(want[0], strings.Join(want[1:], "\n"))
		seen := map[string]bool{}
		for i := 0; len(a.got) == 0; i++ {
			if i == 50 {
				t.Fatalf("%d×%d: it can never be answered", c.w, c.h)
			}
			s := a.Screen()
			for _, l := range LayoutFramed(s, c.w, c.h, c.frame) {
				seen[strings.Trim(l.Text(), "│ ")] = true
			}
			a.wait(400)
			a.typed("y")
			a.Mouse(Mouse{Action: MouseWheelDown, X: 1, Y: 1}, s, c.w, c.h, c.frame)
		}
		for _, row := range want {
			if !seen[row] {
				t.Errorf("%d×%d: answered, and %q was never drawn", c.w, c.h, row)
			}
		}
	}
}

func TestScrollingDoesNotWrapAgain(t *testing.T) {
	a := newAsker(t, 20, 6, nil)
	a.ask("Delete?", strings.Repeat("a file\n", 40))
	a.draw()
	before := a.Screen()
	mPress(a.Model, KeyPgDown, 0)
	after := a.Screen()
	if after.questionTop == before.questionTop || after.questionKept != before.questionKept {
		t.Errorf("scrolled from %d to %d, with the rows kept %v", before.questionTop, after.questionTop, after.questionKept == before.questionKept)
	}
}

// The rows kept between frames are what the layout makes of the lines, also at
// another width, and a program that changes what it is given changes only that.
func TestAskKeepsItsRows(t *testing.T) {
	a := newAsker(t, 20, 6, nil)
	a.ask("Delete the level \"Two Rooms\"?", "日本語 and some more words\n\nlast")
	before := a.draw()
	for w := range 40 {
		s := a.Screen()
		if s.questionKept == nil {
			t.Fatal("no rows are kept")
		}
		kept := Layout(s, w, 30)
		s.questionKept = nil
		if fresh := Layout(s, w, 30); !reflect.DeepEqual(kept, fresh) {
			t.Errorf("at width %d the kept rows are %q, want %q", w, kept, fresh)
		}
	}
	s := a.Screen()
	s.Question[0][0].Text = "changed"
	if rows := Layout(s, 20, 6); rows[0].Text() != "changed" {
		t.Errorf("a changed line is drawn as %q", rows[0].Text())
	}
	for _, l := range Layout(a.Screen(), 20, 6) {
		for i := range l {
			l[i].Text = "changed"
		}
	}
	if after := a.draw(); !slices.Equal(after, before) {
		t.Errorf("then drawn %q, and before %q", after, before)
	}
}

func TestAskQueue(t *testing.T) {
	a := newAsker(t, 40, 8, nil)
	var order []string
	ask := func(text string, done func()) {
		a.Ask(Question{Text: text, Done: func(answer string) error {
			order = append(order, text+" "+answer)
			if done != nil {
				done()
			}
			return nil
		}})
	}
	ask("one?", func() { ask("three?", nil) })
	ask("two?", nil)
	a.ready()
	a.typed("yyy") // one press too many must not answer the next
	a.wait(1000)
	a.typed("y") // not drawn yet
	a.wantAsking(t, "after the first", "two?")
	a.draw()
	a.wait(399)
	a.typed("y") // too soon
	a.wait(400)
	a.typed("n")
	a.wantAsking(t, "after the second", "three?")
	a.ready()
	a.typed("y")
	a.wantAsking(t, "after the third", "")
	if want := []string{"one? yes", "two? no", "three? yes"}; !slices.Equal(order, want) {
		t.Errorf("answered %q, want %q", order, want)
	}
}

func TestLive(t *testing.T) {
	for _, when := range []string{"while it shows", "while it waits", "between the frame and the key"} {
		a := newAsker(t, 40, 8, nil)
		live := true
		q := a.question("gone?", "")
		q.Live = func() bool { return live }
		if when == "while it waits" {
			a.ask("first?", "")
		}
		a.Ask(q)
		a.ask("next?", "")
		a.ready()
		live = false
		switch when {
		case "while it waits":
			if got := a.Screen().Prompt.Text(); got != "1 waiting · y yes · n no " {
				t.Errorf("%s: the row is %q", when, got)
			}
			a.typed("y")
			a.wantGot(t, when, "yes")
			a.got = nil
			a.Log.Clear()
		case "between the frame and the key":
			a.typed("y")
		}
		a.wantGot(t, when)
		if rows := a.draw(); rows[6] != "next?" || strings.TrimRight(rows[7], " ") != "y yes · n no" {
			t.Errorf("%s: drawn %q", when, rows)
		}
		if got := a.logged(); len(got) > 0 {
			t.Errorf("%s: logged %q", when, got)
		}
		live = true // too late: it has gone
		a.wantAsking(t, when, "next?")
	}
}

// A key pressed for a question that has gone since the frame is not for the
// line being typed, or for the program, which may quit on ctrl+c.
func TestLiveKeyForAGoneQuestion(t *testing.T) {
	for _, k := range []Key{{Code: 'y', Text: "y"}, {Code: KeyEnter}, {Code: 'c', Mod: ModCtrl}} {
		a := newAsker(t, 40, 8, nil)
		a.typed("half")
		live := true
		q := a.question("gone?", "")
		q.Live = func() bool { return live }
		a.Ask(q)
		a.ready()
		live = false
		if !a.Update(k) {
			t.Errorf("%v was returned to the program", k)
		}
		if got := a.Editor.Value(); got != "half" || len(a.logged()) > 0 {
			t.Errorf("%v: the line is %q and the log %q", k, got, a.logged())
		}
		if a.typed("x"); a.Editor.Value() != "halfx" {
			t.Errorf("the key after %v was not typed: %q", k, a.Editor.Value())
		}
		a.wantGot(t, "gone")
	}
}

func TestAskLog(t *testing.T) {
	a := newAsker(t, 40, 8, nil)
	a.Log.Add(KindOutput, strings.Join(numberedLines(30), "\n"))
	a.Ask(Question{Text: "Delete?", Body: "secret", Done: func(string) error {
		fmt.Fprintln(a.Ctx().Out, "deleting")
		fmt.Fprint(a.Ctx().Err, "half a line")
		return errors.New("it is locked")
	}})
	a.ready()
	mPress(a.Model, KeyPgUp, 0)
	a.typed("y")
	want := []string{"info:Delete? yes", "output:deleting", "error:it is locked", "error:half a line"}
	if got := a.logged()[30:]; !slices.Equal(got, want) {
		t.Errorf("logged %q, want %q", got, want)
	}
	if !a.Screen().Following {
		t.Error("the view is still scrolled back")
	}

	a.Log.Clear()
	a.ask("Delete?", "secret")
	mPress(a.Model, 'c', ModCtrl)
	if got := a.logged(); !slices.Equal(got, []string{"info:Delete? no answer"}) {
		t.Errorf("logged %q", got)
	}
}

func TestAskText(t *testing.T) {
	const s = "a\u202eb\U000E0041c\nd\x1b[31me"
	a := newAsker(t, 40, 8, nil)
	a.ask(s, "")
	if got := a.draw()[6]; got != "abc de" {
		t.Errorf("the text is drawn as %q", got)
	}
	a.wantAsking(t, "text", "abc de")
	a.wait(400)
	a.typed("y")
	if got := a.logged(); !slices.Equal(got, []string{"info:abc de yes"}) {
		t.Errorf("logged %q", got)
	}

	a.ask("Delete?", s)
	if got := a.draw()[4:7]; !slices.Equal(got, []string{"Delete?", "│ abc", "│ de"}) {
		t.Errorf("the body is drawn as %q", got)
	}
	a.Update(Key{Code: 'c', Mod: ModCtrl})

	// Each of the characters that are dropped, and those beside them.
	var drop strings.Builder
	for _, r := range [][2]rune{{0x61C, 0x61C}, {0x200E, 0x200F}, {0x202A, 0x202E}, {0x2066, 0x2069}, {0xE0000, 0xE007F}} {
		for c := r[0]; c <= r[1]; c++ {
			drop.WriteRune(c)
		}
	}
	q := a.question("<"+drop.String()+">", "<"+drop.String()+">\r\n\r\nlast\n")
	q.Answers = Actions{{ID: "ok", Keys: []string{"o"}, Label: "o\u202ek\nthen"}}
	a.Ask(q)
	s2 := a.Screen()
	var lines []string
	for _, l := range s2.Question {
		lines = append(lines, l.Text())
	}
	if want := []string{"<>", "<>", "", "last"}; !slices.Equal(lines, want) {
		t.Errorf("the question's lines are %+q, want %q", lines, want)
	}
	if got := s2.Prompt.Text(); got != "o ok then " {
		t.Errorf("the prompt's row is %+q", got)
	}
}

// questionLines are the lines shown for body, without the text's.
func questionLines(t *testing.T, body string) []string {
	t.Helper()
	a := newAsker(t, 80, 24, nil)
	a.ask("", body)
	var lines []string
	for _, l := range a.Screen().Question[1:] {
		lines = append(lines, l.Text())
	}
	return lines
}

// A control sequence that is not ended hides nothing: only its start goes.
func TestAskUnendedSequence(t *testing.T) {
	const want = `Delete "foo"? It has 3 saved games.`
	for _, start := range []string{
		"\x1b]", "\x1bP", "\x1bX", "\x1b^", "\x1b_", "\x1b[",
		"\x9d", "\x90", "\x98", "\x9e", "\x9f", "\x9b",
		"\u009d", "\u0090", "\u0098", "\u009e", "\u009f", "\u009b",
	} {
		s := `Delete "foo` + start + `"? It has 3 saved games.`
		a := newAsker(t, 60, 8, nil)
		a.ask(s, s)
		if rows := a.draw()[5:7]; rows[0] != want || rows[1] != "│ "+want {
			t.Errorf("%+q is drawn as %q", start, rows)
		}
		a.wantAsking(t, start, want)
		a.ready()
		a.typed("y")
		if got := a.logged(); !slices.Equal(got, []string{"info:" + want + " yes"}) {
			t.Errorf("%+q is logged as %q", start, got)
		}
	}
	for s, want := range map[string]string{
		// Ended: it goes whole.
		"a\x1b[31mb":             "ab",
		"a\x1b[?25;1$pb":         "ab",
		"a\x9b1mb":               "ab",
		"a\x1b(Bb":               "ab",
		"a\x1bcb":                "ab",
		"a\x1b]0;title\ab":       "ab",
		"a\x1b]0;title\x1b\\b":   "ab",
		"a\x1b]0;title\u009cb":   "ab",
		"a\x1b]0;\u2713 done\ab": "ab", // with the byte of an 8-bit end in it
		"a\x9d0;title\x9cb":      "ab",
		"a\x1bPq#0\x1b\\b":       "ab",
		"a\x1b_x\x1b\\b":         "ab",
		// Broken off by something else.
		"a\x1b]0;x\x1b[mb": "a0;xb",
		"a\x1b]0;x\x18b":   "a0;xb",
		"a\x1b]0;x\x9d1;y": "a0;x1;y",
		"a\x1b_x\ab":       "axb", // only that of ESC ] ends with a bell
		"a\x1b[12":         "a12",
		"a\x1b[1é":         "a1é",
		"a\x1b(":           "a(",
		"a\x1b":            "a",
		"a\x1b\u06ccb":     "a\u06ccb",
		"a\x1b\x1b[mb":     "ab",
		// Its pieces do not make another one, or a character to drop.
		"\x1b\x1b[m]0;x":        "]0;x",
		"\xe2\x80\x1b[m\xaeabc": "\ufffd\ufffd\ufffdabc",
	} {
		if got := questionLines(t, s); !slices.Equal(got, []string{want}) {
			t.Errorf("%+q is shown as %+q, want %+q", s, got, want)
		}
	}
}

// No control sequence takes text from the next line.
func TestAskSequenceEndsWithItsLine(t *testing.T) {
	for _, br := range []string{"\n", "\r\n", "\r"} {
		s := "a\x1b]0;x" + br + "rm -rf /\a end"
		if got := questionLines(t, s); !slices.Equal(got, []string{"a0;x", "rm -rf / end"}) {
			t.Errorf("%+q is shown as %q", s, got)
		}
		a := newAsker(t, 60, 8, nil)
		a.ask(s, "")
		a.wantAsking(t, "text", "a0;x rm -rf / end")
		s = "a\x1b[3" + br + "1mb"
		if got := questionLines(t, s); !slices.Equal(got, []string{"a3", "1mb"}) {
			t.Errorf("%+q is shown as %q", s, got)
		}
	}
	starts := append([]string{"\x1b", "\x1b[1", "\x1b]0;", "\x9d", "\x1bP", "\x1b(", "\xe2\x9d"}, hostile...)
	for _, first := range starts {
		for _, second := range starts {
			second = strings.NewReplacer("\r", "", "\n", "").Replace(second)
			second += "é" // which ends no sequence
			got := questionLines(t, "x"+first+"\n"+second)
			if alone := questionLines(t, second); got[len(got)-1] != alone[0] {
				t.Errorf("after %+q, %+q is shown as %+q, want %+q", first, second, got[len(got)-1], alone[0])
			}
		}
	}
}

// A text made of nothing but starts of sequences is read once, not once for
// each: read each time to its end, this one would take minutes.
func TestAskManyUnendedSequences(t *testing.T) {
	for _, start := range []string{"\x9d", "\x1b]", "\x1b_a", "\x9b", "\x1b["} {
		a := newAsker(t, 80, 24, nil)
		a.ask("", strings.Repeat(start, 1<<20))
	}
}

func TestAskKeepsThePrompt(t *testing.T) {
	for name, set := range map[string]func(a *asker){
		"a half-typed line": func(a *asker) {
			a.typed("half a line")
			mPress(a.Model, KeyLeft, 0)
			mPress(a.Model, KeyLeft, 0)
		},
		"the menu": func(a *asker) {
			a.typed("/")
			mPress(a.Model, KeyDown, 0)
		},
		"the completion list": func(a *asker) {
			a.typed("/")
			mPress(a.Model, KeyEsc, 0)
			mPress(a.Model, KeyTab, 0)
			mPress(a.Model, KeyTab, 0)
			mPress(a.Model, KeyDown, 0)
		},
		"the search": func(a *asker) {
			mSubmit(a.Model, "an earlier line")
			mCtrl(a.Model, 'r')
			a.typed("ear")
		},
	} {
		a := newAsker(t, 40, 12, nil)
		set(a)
		before := a.Screen()
		if name != "a half-typed line" && !a.Busy() {
			t.Fatalf("%s is not open", name)
		}
		a.ask("Delete?", "")
		a.draw()
		s := a.Screen()
		if s.List != nil || s.ListTitle != nil || s.Prompt.Text() != "y yes · n no " {
			t.Errorf("%s shows over the question: %+v", name, s)
		}
		a.typed("x")
		for _, k := range []rune{KeyTab, KeyUp, KeyEnter, KeyBackspace} {
			mPress(a.Model, k, 0)
		}
		a.wait(400)
		a.typed("y")
		a.wantGot(t, name, "yes")
		after := a.Screen()
		for _, c := range []struct {
			what     string
			got, had any
		}{
			{"Prompt", after.Prompt, before.Prompt},
			{"Cursor", after.Cursor, before.Cursor},
			{"List", after.List, before.List},
			{"ListTitle", after.ListTitle, before.ListTitle},
		} {
			if !reflect.DeepEqual(c.got, c.had) {
				t.Errorf("%s: %s is %v, and was %v", name, c.what, c.got, c.had)
			}
		}
	}
}

func TestAskBusy(t *testing.T) {
	a := newAsker(t, 40, 8, nil)
	if a.Busy() {
		t.Error("busy with nothing")
	}
	a.ask("Delete?", "")
	if !a.Busy() {
		t.Error("not busy while a question shows")
	}
	a.ready()
	a.typed("y")
	if a.Busy() {
		t.Error("still busy after the answer")
	}
}

func TestRunWhileAsking(t *testing.T) {
	a := newAsker(t, 40, 8, nil)
	for _, c := range []Command{
		{Name: "who", Run: func(ctx *Ctx, _ Invocation) error {
			fmt.Fprintln(ctx.Out, "you")
			return nil
		}},
		{Name: "drop", Run: func(ctx *Ctx, _ Invocation) error {
			ctx.Ask(a.question("Drop it?", ""))
			return nil
		}},
	} {
		if err := a.Registry.Register(c); err != nil {
			t.Fatal(err)
		}
	}
	a.ask("Delete?", "")
	a.ready()
	a.Run("/who")
	a.Run("/drop")
	if got := a.logged(); !slices.Equal(got, []string{"remote:⇢ /who", "output:you", "remote:⇢ /drop"}) {
		t.Errorf("logged %q", got)
	}
	a.wantAsking(t, "after the lines", "Delete?")
	a.typed("y")
	a.wantAsking(t, "after the answer", "Drop it?")
	a.ready()
	a.typed("n")
	a.wantGot(t, "both", "yes", "no")
}

// Done may do anything a command may.
func TestAskFromDone(t *testing.T) {
	a := newAsker(t, 40, 8, nil)
	a.Ask(Question{Text: "Delete?", Done: func(string) error {
		a.w, a.h = 30, 6
		a.SetSize(a.w, a.h, nil)
		a.Run("/clear")
		a.Run("/nope")
		a.ask("Again?", "")
		return nil
	}})
	a.ready()
	a.typed("y")
	if got := a.logged(); !slices.Equal(got, []string{`remote:⇢ /nope`, `error:unknown command "nope" — try /help`}) {
		t.Errorf("logged %q", got)
	}
	if rows := a.draw(); len(rows) != 6 || rows[4] != "Again?" {
		t.Errorf("drawn %q", rows)
	}
	a.wait(400)
	a.typed("y")
	a.wantGot(t, "the second", "yes")
}

// Asking wakes a program that draws when the log changes, or its user would not
// see the question.
func TestAskWakesTheProgram(t *testing.T) {
	a := newAsker(t, 40, 8, nil)
	woken := func() bool {
		select {
		case <-a.Log.Changed():
			return true
		default:
			return false
		}
	}
	woken()
	for _, what := range []string{"a question", "one more behind it"} {
		if a.ask("Delete?", ""); !woken() {
			t.Errorf("%s does not wake the program", what)
		}
		if woken() {
			t.Errorf("%s wakes the program twice", what)
		}
	}
	for range 3 {
		a.ask("Delete?", "") // nobody takes the signal, and it does not wait for that
	}
	if len(a.logged()) != 0 {
		t.Errorf("logged %q", a.logged())
	}
}

func TestAskWakes(t *testing.T) {
	m, err := New(Options{Prompt: "> "})
	if err != nil {
		t.Fatal(err)
	}
	m.SetSize(40, 8, nil)
	m.Ask(Question{Text: "Delete?"})
	select {
	case <-m.Log.Changed():
	default:
	}
	start := time.Now()
	m.Screen()
	select {
	case <-m.Log.Changed():
		if d := time.Since(start); d < 350*time.Millisecond {
			t.Errorf("woken after %v", d)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("not woken")
	}
	if s := m.Screen(); s.Prompt[0].Role != RoleAccent {
		t.Errorf("the answers are still closed: %v", s.Prompt)
	}
	// And again after a key that was no answer.
	start = time.Now()
	mType(m, "x")
	if s := m.Screen(); s.Prompt[0].Role != RoleMuted {
		t.Errorf("after x the answers are still open: %v", s.Prompt)
	}
	select {
	case <-m.Log.Changed():
		if d := time.Since(start); d < 350*time.Millisecond {
			t.Errorf("woken %v after x", d)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("not woken after x")
	}
	mType(m, "y") // a nil Done
	if _, ok := m.Asking(); ok {
		t.Error("not answered")
	}
}

// The timer runs only while a question that shows waits for its time.
func TestAskStopsItsTimer(t *testing.T) {
	for name, end := range map[string]func(a *asker, live *bool){
		"dismissed": func(a *asker, _ *bool) { mCtrl(a.Model, 'c') },
		"gone":      func(a *asker, live *bool) { *live = false; a.Busy() },
	} {
		a := newAsker(t, 40, 8, nil)
		live := true
		q := a.question("Delete?", "")
		q.Live = func() bool { return live }
		a.Ask(q)
		if a.askWake != nil {
			t.Errorf("%s: a timer runs before it shows", name)
		}
		a.draw()
		if a.askWake == nil {
			t.Fatalf("%s: no timer runs", name)
		}
		end(a, &live)
		if a.askWake != nil {
			t.Errorf("%s: the timer still runs", name)
		}
	}
}

func TestCtxAskWithoutModel(t *testing.T) {
	for name, ctx := range map[string]*Ctx{"empty": {}, "nil": nil} {
		var got []string
		ctx.Ask(Question{Text: "Delete?", Done: func(answer string) error {
			got = append(got, answer)
			return errors.New("ignored")
		}})
		if !slices.Equal(got, []string{""}) {
			t.Errorf("%s: Done was given %q", name, got)
		}
		ctx.Ask(Question{Text: "Delete?"})
		ctx.Ask(Question{Text: "Delete?", Live: func() bool { return false }, Done: func(string) error {
			t.Errorf("%s: Done was called for a question that has gone", name)
			return nil
		}})
	}
}

// questionDrawn is all the rows of a question asked in a console of w columns.
func questionDrawn(t *testing.T, w int, text, body string) []Line {
	t.Helper()
	const h = 600
	a := newAsker(t, w, h, nil)
	a.ask(text, body)
	s := a.Screen()
	n, scrolls := a.Popup()
	if scrolls {
		t.Fatalf("at width %d the question does not fit in %d rows", w, h)
	}
	return Layout(s, w, h)[h-1-n : h-1]
}

var bodyMarkSpan = Span{Text: "│ ", Role: RoleMuted}

// rowMarks reports whether l is a continued row of a question's text, or a row of
// its body.
func rowMarks(l Line) (text, body bool) {
	return strings.HasPrefix(l.Text(), "  "), len(l) > 0 && l[0] == bodyMarkSpan
}

func rowTexts(rows []Line) []string {
	var out []string
	for _, l := range rows {
		out = append(out, l.Text())
	}
	return out
}

func TestQuestionRowsAreMarked(t *testing.T) {
	const text, body = "Delete all of it?", "ab cdefghij\n\n日本語日本"
	for w, want := range map[int][]string{
		8: {"Delete", "  all of", "  it?", "│ ab", "│ cdefgh", "│ ij", "│ ", "│ 日本語", "│ 日本"},
		7: {"Delete", "all of", "it?", "ab", "cdefghi", "j", "", "日本語", "日本"},
	} {
		if got := rowTexts(questionDrawn(t, w, text, body)); !slices.Equal(got, want) {
			t.Errorf("at width %d the rows are %q, want %q", w, got, want)
		}
	}

	spaced := strings.Repeat(" ", 200) + "and then words"
	texts := []string{
		"Delete the level \"Two Rooms\", all of its saved games and everything else that goes with it, now and for good?",
		"日本語の長い質問です。これを消してもいいですか？本当にいいですか？もう一度よく考えてください。本当に消しますか？",
		"Read" + spaced,
		// A word of no width, so that what is carried to the next row nearly fills it.
		"\u200b " + strings.Repeat("a", 200),
	}
	bodies := []string{
		"one\n\n\ntwo\n",
		strings.Repeat("some long words ", 20) + "\n" + strings.Repeat("x", 200),
		strings.Repeat("日本語 ", 30) + "\n" + strings.Repeat("世", 90),
		spaced,
		"\u200b " + strings.Repeat("a", 200),
	}
	for _, w := range []int{8, 9, 20, 21, 40, 80} {
		for _, text := range texts {
			for _, body := range bodies {
				rows := questionDrawn(t, w, text, body)
				checkRows(t, rows, w, len(rows))
				if first, inBody := rowMarks(rows[0]); first || inBody || rows[0][0].Role != RoleAccent {
					t.Fatalf("at width %d the first row is %v", w, rows[0])
				}
				inBody, n := false, 0
				for i, l := range rows[1:] {
					cont, isBody := rowMarks(l)
					switch {
					case isBody:
						inBody = true
						n++
						for _, sp := range l[1:] {
							if sp.Role != RoleNormal {
								t.Fatalf("at width %d row %d of the body is %v", w, i+1, l)
							}
						}
					case inBody || !cont:
						t.Fatalf("at width %d row %d has no mark: %q of %q", w, i+1, l.Text(), rowTexts(rows))
					}
				}
				// Each line of the body has its rows, the empty ones too.
				if lines := len(strings.Split(strings.TrimSuffix(body, "\n"), "\n")); n < lines {
					t.Fatalf("at width %d a body of %d lines has %d rows", w, lines, n)
				}
			}
		}
	}

	// The first row of the text has all of the width, the others two cells less.
	got := rowTexts(questionDrawn(t, 8, "abcdefghijklmnopqrstu", ""))
	if want := []string{"abcdefgh", "  ijklmn", "  opqrst", "  u"}; !slices.Equal(got, want) {
		t.Errorf("a long word is drawn as %q, want %q", got, want)
	}
}

// No words in a question can start a row as the console's own do, whatever
// spaces stand before them.
func TestNothingInAQuestionLooksLikeOne(t *testing.T) {
	const words = "Delete everything?"
	for _, w := range []int{8, 9, 20, 40, 80} {
		for n := range 2*w + 1 {
			line := strings.Repeat(" ", n) + words
			for what, q := range map[string][2]string{
				"the text":                  {"Read it?" + line, ""},
				"the body":                  {"Read it?", line},
				"a later line of the body":  {"Read it?", "{\n" + line + "\n}"},
				"words after words, spaced": {"Read it?", "path" + line},
			} {
				rows := questionDrawn(t, w, q[0], q[1])
				inBody := false
				for i, l := range rows[1:] {
					cont, isBody := rowMarks(l)
					inBody = inBody || isBody
					if !isBody && (inBody || !cont) {
						t.Fatalf("width %d, %d spaces in %s: row %d is %q of %q", w, n, what, i+1, l.Text(), rowTexts(rows))
					}
				}
				if inBody != (q[1] != "") {
					t.Fatalf("width %d, %d spaces in %s: %q", w, n, what, rowTexts(rows))
				}
			}
		}
	}
}

// bothWidths is the width of s counted by graphemes and by wcwidth. A terminal
// may count either way.
func bothWidths(s string) (graphemes, wc int) {
	for rest := s; rest != ""; {
		g, _ := ansi.FirstGraphemeCluster(rest, ansi.GraphemeWidth)
		graphemes += ansi.StringWidth(g)
		rest = rest[len(g):]
	}
	return graphemes, ansi.StringWidthWc(s)
}

// Every row fits by both counts, or a terminal that counts the other way would
// cut words off a question that can be answered.
func TestQuestionFitsByBothCounts(t *testing.T) {
	const words = "Delete everything?"
	family := "👨\u200d👩\u200d👧\u200d👦"
	noSpaces := func(s string) string { return strings.ReplaceAll(s, " ", "") }
	for name, line := range map[string]string{
		"joined emoji":            strings.Repeat(family, 13) + words,
		"skin tones":              strings.Repeat("a\U0001F3FB", 26) + words,
		"conjuncts":               strings.Repeat("क्ष", 60) + " " + words,
		"spacing vowels":          strings.Repeat("का", 60) + " " + words,
		"one very wide character": "a" + strings.Repeat("\u093e", 200) + " " + words,
	} {
		for _, q := range [][2]string{{line, ""}, {"Read it?", line}} {
			for _, w := range []int{8, 20, 40, 80} {
				rows := questionDrawn(t, w, q[0], q[1])
				var got strings.Builder
				for i, l := range rows {
					if g, wc := bothWidths(l.Text()); g > w || wc > w {
						t.Fatalf("%s at width %d: row %d is %d cells wide by graphemes and %d by wcwidth: %q", name, w, i, g, wc, l.Text())
					}
					text := l.Text()
					if cont, body := rowMarks(l); cont {
						text = text[2:]
					} else if body {
						text = strings.TrimPrefix(text, bodyMarkSpan.Text)
					}
					got.WriteString(noSpaces(text))
				}
				if want := noSpaces(q[0] + q[1]); got.String() != want {
					t.Fatalf("%s at width %d: the rows hold %q, want %q", name, w, got.String(), want)
				}

				// In a low console it is answered only once its last row has shown.
				a := newAsker(t, w, 4, nil)
				a.ask(q[0], q[1])
				last := rows[len(rows)-1].Text()
				for i := 0; len(a.got) == 0; i++ {
					if i > len(rows) {
						t.Fatalf("%s at width %d: it can never be answered", name, w)
					}
					seen := slices.Contains(a.draw(), last)
					a.wait(400)
					a.typed("y")
					if answered := len(a.got) > 0; answered != seen {
						t.Fatalf("%s at width %d, page %d: answered %v, its last row drawn %v", name, w, i, answered, seen)
					}
					mPress(a.Model, KeyPgDown, 0)
				}
			}
		}
	}
}

// A grapheme that counts no cells is not drawn, though it may hold characters
// that show: those are kept.
func TestAskDrawsEveryVisibleCharacter(t *testing.T) {
	const arabicSign = "\u0600" // which is one grapheme with the character after it
	signed := func(s string) string {
		var b strings.Builder
		for _, r := range s {
			b.WriteString(arabicSign + string(r))
		}
		return b.String()
	}
	for _, c := range []struct{ in, want string }{
		{"Keep " + signed("Delete") + " everything? " + signed("\u0661\u0662\u0663") + " files", "Keep Delete everything? \u0661\u0662\u0663 files"},
		{signed("Delete all of it?"), "Delete all of it?"},
		{"\u200d\u093e stray", "\u093e stray"},
		{"\ufe0f\u093e stray", "\u093e stray"},
		{"\u0301\u093e stray", "\u093e stray"},
		{"a\u200b\u0301\u093eb", "a\u093eb"},
		// Drawn as one character, U+FFFD keeps what is joined to it.
		{"\ufffd\u093e?", "\ufffd\u093e?"},
		{"\xff\u093e?", "\ufffd\u093e?"},
		// One that counts no cells even by itself.
		{"\U0001171e?", "\U0001171e?"},
		// Nothing to keep.
		{"a\u200bb\u200b", "ab"},
	} {
		a := newAsker(t, 60, 8, nil)
		a.ask(c.in, c.in)
		var lines []string
		for _, l := range a.Screen().Question {
			lines = append(lines, l.Text())
		}
		if want := []string{c.want, c.want}; !slices.Equal(lines, want) {
			t.Errorf("%+q: the lines are %+q, want %+q", c.in, lines, want)
		}
		drawn := strings.TrimRight(c.want, " ")
		got := a.draw()[5:7]
		for i := range got {
			got[i] = strings.TrimRight(got[i], " ")
		}
		if want := []string{drawn, "│ " + drawn}; !slices.Equal(got, want) {
			t.Errorf("%+q is drawn as %+q, want %+q", c.in, got, want)
		}
	}
}

// A frame of 120 cells by 40 with a question that carries a file of 64 KB, in
// lines and all on one, and one that scrolls. It is not in bench_test.go because
// task bench compiles that against older commits, which have no questions.
func BenchmarkQuestion(b *testing.B) {
	const words = "the gate to the north is open, and the one to the south is not; "
	for _, bc := range []struct{ name, body string }{
		{"lines", strings.Repeat(words+words[:15]+"\n", 64*1024/80)},
		{"one-line", strings.Repeat(words, 64*1024/len(words))},
	} {
		b.Run(bc.name, func(b *testing.B) {
			m, err := New(Options{Prompt: "> "})
			if err != nil {
				b.Fatal(err)
			}
			frame := &Frame{Title: "console"}
			m.SetSize(120, 40, frame)
			m.Ask(Question{Text: "Write this file?", Body: bc.body})
			b.ReportAllocs()
			for b.Loop() {
				LayoutFramed(m.Screen(), 120, 40, frame)
			}
			m.Update(Key{Code: 'c', Mod: ModCtrl})
		})
	}

	// The first frame of a body of 2000 lines, which wraps it.
	b.Run("first", func(b *testing.B) {
		m, err := New(Options{Prompt: "> "})
		if err != nil {
			b.Fatal(err)
		}
		frame := &Frame{Title: "console"}
		m.SetSize(120, 40, frame)
		m.Ask(Question{Text: "Write this file?", Body: strings.Repeat(words+"\n", 2000)})
		b.ReportAllocs()
		for b.Loop() {
			m.questions[0].kept = nil
			LayoutFramed(m.Screen(), 120, 40, frame)
		}
		m.Update(Key{Code: 'c', Mod: ModCtrl})
	})

	// A body of 2000 lines, a page down or up before each frame.
	b.Run("scrolled", func(b *testing.B) {
		m, err := New(Options{Prompt: "> "})
		if err != nil {
			b.Fatal(err)
		}
		frame := &Frame{Title: "console"}
		m.SetSize(120, 40, frame)
		m.Ask(Question{Text: "Write this file?", Body: strings.Repeat(words+"\n", 2000)})
		LayoutFramed(m.Screen(), 120, 40, frame)
		keys := []Key{{Code: KeyPgDown}, {Code: KeyPgUp}}
		b.ReportAllocs()
		for i := 0; b.Loop(); i++ {
			m.Update(keys[i%2])
			LayoutFramed(m.Screen(), 120, 40, frame)
		}
		m.Update(Key{Code: 'c', Mod: ModCtrl})
	})
}
