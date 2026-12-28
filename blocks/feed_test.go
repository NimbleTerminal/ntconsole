// Copyright (c) 2026 Neomantra Corp.

package blocks

import (
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"nimbleterminal.dev/ntconsole"
)

func quietFeed(max int) *Feed { return newFeed(max, func() {}) }

// add adds a block with each title.
func add(f *Feed, titles ...string) []*Block {
	var bs []*Block
	for _, t := range titles {
		bs = append(bs, f.Add(Info{Title: t}))
	}
	return bs
}

func setState(b *Block, s State) { b.Update(func(i *Info) { i.State = s }) }

func wantText(t *testing.T, b *Block, want string) {
	t.Helper()
	if got := b.Text(); got != want {
		t.Errorf("text %q, want %q", got, want)
	}
}

// within fails the test if fn takes longer than d: it hangs, most likely.
func within(t *testing.T, d time.Duration, what string, fn func()) {
	t.Helper()
	done := make(chan struct{})
	go func() { defer close(done); fn() }()
	select {
	case <-done:
	case <-time.After(d):
		t.Fatalf("%s: not done after %v", what, d)
	}
}

func TestWritePieces(t *testing.T) {
	f := quietFeed(0)
	b := f.Add(Info{Title: "build"})
	fmt.Fprint(b, "one\ntw")
	wantText(t, b, "one\ntw")
	fmt.Fprint(b, "o\x1b[3")
	fmt.Fprint(b, "1m!\n")
	wantText(t, b, "one\ntwo!")
	fmt.Fprint(b, "part")
	b.Append(ntconsole.Line{{Text: "a\nb", Role: ntconsole.RoleAccent}})
	wantText(t, b, "one\ntwo!\npart\na\nb")
	fmt.Fprint(b, "gone")
	b.Replace(ntconsole.Line{{Text: "new"}})
	wantText(t, b, "new")
	fmt.Fprint(b, "next")
	wantText(t, b, "new\nnext")
	b.Append() // ends the line
	fmt.Fprint(b, "\n\nlast\n")
	wantText(t, b, "new\nnext\n\n\nlast")
	b.Replace()
	wantText(t, b, "")
}

// A character split between two writes is one character.
func TestWriteSplitCharacter(t *testing.T) {
	b := quietFeed(0).Add(Info{Title: "build"})
	for _, c := range []byte("né 漢") {
		if n, err := b.Write([]byte{c}); n != 1 || err != nil {
			t.Fatalf("Write = %d, %v", n, err)
		}
	}
	wantText(t, b, "né 漢")
}

// A role changed in the middle of a line is that of the rest of the line.
func TestWriteRoles(t *testing.T) {
	const normal, bad = ntconsole.RoleNormal, ntconsole.RoleError
	type piece struct {
		role ntconsole.Role
		text string
	}
	for _, tc := range []struct {
		what   string
		pieces []piece
		want   ntconsole.Line
	}{
		{"two roles", []piece{{normal, "hall-3.txt: "}, {bad, "missing"}}, ntconsole.Line{{Text: "hall-3.txt: "}, {Text: "missing", Role: bad}}},
		{"and back", []piece{{normal, "a"}, {bad, "b"}, {bad, "c"}, {normal, "d"}}, ntconsole.Line{{Text: "a"}, {Text: "bc", Role: bad}, {Text: "d"}}},
		{"nothing in one", []piece{{normal, "a"}, {bad, "\x1b[m"}, {normal, "b"}}, ntconsole.Line{{Text: "a"}, {Text: "b"}}},
		{"nothing in the first", []piece{{normal, "\a"}, {bad, "b"}}, ntconsole.Line{{Text: "b", Role: bad}}},
		{"a control sequence split", []piece{{normal, "a\x1b[3"}, {bad, "1mb"}}, ntconsole.Line{{Text: "a"}, {Text: "b", Role: bad}}},
		{"a character split", []piece{{normal, "a\xe6\xbc"}, {bad, "\xa2b"}}, ntconsole.Line{{Text: "a"}, {Text: "漢b", Role: bad}}},
		{"one like U+FFFD split", []piece{{normal, "a\xef"}, {bad, "\xac\x80b"}}, ntconsole.Line{{Text: "a"}, {Text: "\ufb00b", Role: bad}}},
	} {
		b := quietFeed(0).Add(Info{Title: "build"})
		for _, p := range tc.pieces {
			b.Update(func(i *Info) { i.Role = p.role })
			fmt.Fprint(b, p.text)
			b.Text() // as a frame in between
		}
		if got := b.at(0).line; !slices.Equal(got, tc.want) {
			t.Errorf("%s: %+v, want %+v", tc.what, got, tc.want)
		}
		fmt.Fprint(b, "\nnext")
		last := ntconsole.Line{{Text: "next", Role: tc.pieces[len(tc.pieces)-1].role}}
		if got := b.at(0).line; !slices.Equal(got, tc.want) {
			t.Errorf("%s, ended: %+v, want %+v", tc.what, got, tc.want)
		}
		if got := b.at(1).line; !slices.Equal(got, last) {
			t.Errorf("%s: the next line is %+v, want %+v", tc.what, got, last)
		}
	}
}

// Lines keep the roles of their spans, across a line break too.
func TestAppendRoles(t *testing.T) {
	b := quietFeed(0).Add(Info{Title: "diff"})
	line := ntconsole.Line{{Text: "-old\n+n", Role: ntconsole.RoleError}, {Text: "ew\x1b[2J", Role: ntconsole.RoleAccent}}
	b.Append(line)
	line[0].Text = "changed after" // the block has its own copy
	want := []ntconsole.Line{
		{{Text: "-old", Role: ntconsole.RoleError}},
		{{Text: "+n", Role: ntconsole.RoleError}, {Text: "ew", Role: ntconsole.RoleAccent}},
	}
	for i, w := range want {
		if got := b.text[i].line; !slices.Equal(got, w) {
			t.Errorf("line %d is %v, want %v", i, got, w)
		}
	}
	if len(b.text) != len(want) {
		t.Errorf("%d lines, want %d", len(b.text), len(want))
	}
}

func TestTitleIsOneLine(t *testing.T) {
	f := quietFeed(0)
	dirty := Info{Title: "a\r\nb\x1b[31m", About: "c\nd\x1b[m", Note: "x\ny"}
	check := func(how string, b *Block) {
		t.Helper()
		if i := b.Info(); i.Title != "a b" || i.About != "c d" || i.Note != "x y" {
			t.Errorf("by %s: title %q, about %q, note %q", how, i.Title, i.About, i.Note)
		}
	}
	check("Add", f.Add(dirty))
	b := f.Add(Info{Title: "x"})
	b.Update(func(i *Info) { *i = dirty })
	check("Update", b)
}

// What a block is about can be what somebody else asked for, and is cleaned as a
// question is: nothing in it hides the rest, or turns it around.
func TestAboutIsCleanedAsAQuestion(t *testing.T) {
	f := quietFeed(0)
	for about, want := range map[string]string{
		"notes.txt \x1b]0;and every level": "notes.txt 0;and every level",
		"notes.txt \x1b[31":                "notes.txt 31",
		"\x1b]0;x\anotes.txt":              "notes.txt",
		"a\u202egnp.lla":                   "agnp.lla",
		"a\U000e0061b":                     "ab",
		"one\x1b]0;\ntwo":                  "one0; two",
		"a\u0600b":                         "ab",
		"日本語 e\u0301":                      "日本語 e\u0301",
	} {
		b := f.Add(Info{Title: "read", About: about})
		if got := b.Info().About; got != want {
			t.Errorf("%+q is cleaned to %+q, want %+q", about, got, want)
		}
		b.Update(func(i *Info) { i.Note = "61%" })
		if got := b.Info().About; got != want {
			t.Errorf("%+q is %+q after an update, want %+q", about, got, want)
		}
		c := newCon(t, 60, 8)
		c.Ask(ntconsole.Question{Text: about})
		if got, _ := c.Asking(); got != want {
			t.Errorf("a question with %+q asks %+q, want %+q", about, got, want)
		}
	}
}

func TestTitledIsSettled(t *testing.T) {
	f := quietFeed(0)
	plain, titled := f.Add(Info{}), f.Add(Info{Title: "maps"})
	plain.Update(func(i *Info) { i.Title, i.Role = "no", ntconsole.RoleError })
	if i := plain.Info(); i.Title != "" || i.Role != ntconsole.RoleError || plain.titled {
		t.Errorf("a plain block became %+v", i)
	}
	titled.Update(func(i *Info) { i.Title, i.Note = "\x1b[m", "61%" })
	if i := titled.Info(); i.Title != "maps" || i.Note != "61%" {
		t.Errorf("a block with a title became %+v", i)
	}
	// A title of nothing that shows is none.
	if b := f.Add(Info{Title: "\n"}); b.titled {
		t.Error("a line break made a title")
	}
}

// A state outside the ones there are is none.
func TestUnknownState(t *testing.T) {
	b := quietFeed(0).Add(Info{Title: "x", State: 77})
	if got := b.Info().State; got != None {
		t.Errorf("state %v", got)
	}
}

func TestStateString(t *testing.T) {
	want := []string{"none", "running", "done", "failed", "skipped"}
	for i, w := range want {
		if got := State(i).String(); got != w {
			t.Errorf("State(%d) = %q, want %q", i, got, w)
		}
	}
}

func TestLimitTakesOldestLines(t *testing.T) {
	f := quietFeed(10)
	old := f.Add(Info{Title: "old"})
	fmt.Fprint(old, "1\n2\n3\n") // 4 lines with its title
	big := f.Add(Info{Title: "big"})
	fmt.Fprint(big, strings.Repeat("x\n", 7)) // 8 more
	wantText(t, old, "3")
	if got := f.Blocks(); !slices.Equal(got, []*Block{old, big}) || old.lost != 2 || f.lines != 10 {
		t.Fatalf("%d blocks held, the oldest without %d lines, %d lines in all; want 2, 2, 10", len(got), old.lost, f.lines)
	}

	// A block goes with the last line of its text.
	fmt.Fprint(big, "x\n")
	if got := f.Blocks(); !slices.Equal(got, []*Block{big}) {
		t.Fatalf("%d blocks held, want only the newest", len(got))
	}
	wantText(t, old, "")
	if n, err := old.Write([]byte("abc\n")); n != 4 || err != nil {
		t.Errorf("writing to a block that is gone = %d, %v", n, err)
	}
	old.Append(ntconsole.Line{{Text: "x"}})
	old.Replace(ntconsole.Line{{Text: "x"}})
	setState(old, Failed)
	wantText(t, old, "")
	if old.Info().State != None || f.lines != 9 {
		t.Errorf("a block that is gone changed: %+v, %d lines held", old.Info(), f.lines)
	}

	fmt.Fprint(big, strings.Repeat("y\n", 5)) // 14 lines by itself
	wantText(t, big, strings.Repeat("x\n", 4)+strings.TrimSuffix(strings.Repeat("y\n", 5), "\n"))
	if big.lost != 4 || big.base != 4 || f.lines != 10 {
		t.Errorf("lost %d, first line %d, %d lines held; want 4, 4, 10", big.lost, big.base, f.lines)
	}
	big.Replace(ntconsole.Line{{Text: "new"}})
	if big.lost != 0 || big.base != 13 || f.lines != 2 {
		t.Errorf("replaced: lost %d, first line %d, %d lines held; want 0, 13, 2", big.lost, big.base, f.lines)
	}
}

// A block that is still written to keeps its newest lines, however many it has
// had and whatever comes after it.
func TestLimitKeepsRunningBlock(t *testing.T) {
	f := quietFeed(100)
	b := f.Add(Info{Title: "server", State: Running})
	for i := range 150 {
		fmt.Fprintln(b, "request", i)
	}
	next := f.Add(Info{Title: "next", State: Running})
	fmt.Fprint(next, strings.Repeat("x\n", 20))
	fmt.Fprintln(b, "FATAL")
	setState(b, Failed)
	want := ""
	for i := 73; i < 150; i++ {
		want += fmt.Sprintln("request", i)
	}
	wantText(t, b, want+"FATAL")
	if b.Info().State != Failed || f.lines != 100 {
		t.Errorf("the block is %v, %d lines held", b.Info().State, f.lines)
	}
}

// Of what is only logged, the feed holds the lines that the log does.
func TestLimitAsInLog(t *testing.T) {
	const most = 20
	l, f := ntconsole.NewLog(most), quietFeed(most)
	l.Observe(f.logged)
	for i := range 200 {
		kind := ntconsole.KindOutput
		if i%7 == 0 {
			kind = ntconsole.KindEcho
		}
		l.Add(kind, strings.TrimSuffix(strings.Repeat(fmt.Sprintln("line", i), 1+i*i%31), "\n"))
		var got, want []string
		for _, b := range f.Blocks() {
			for j := range b.text {
				got = append(got, b.at(j).line.Text())
			}
		}
		for _, e := range l.Entries() {
			want = append(want, e.Text)
		}
		if !slices.Equal(got, want) {
			t.Fatalf("after %d: held %q, the log holds %q", i, got, want)
		}
	}
}

// Blocks with nothing in them count too, or they could pile up for ever.
func TestLimitCountsEmptyBlocks(t *testing.T) {
	f := quietFeed(10)
	for range 50 {
		f.Add(Info{})
	}
	if n := len(f.Blocks()); n != 10 {
		t.Errorf("%d empty blocks held, want 10", n)
	}
}

// Under the smallest limit a block keeps its newest line, a part of one too.
func TestLimitOfOne(t *testing.T) {
	f := quietFeed(1)
	b := f.Add(Info{Title: "x"})
	fmt.Fprint(b, "one\ntw")
	wantText(t, b, "tw")
	fmt.Fprint(b, "o\nthree\n")
	wantText(t, b, "three")
	if f.lines != 2 {
		t.Errorf("%d lines held, want the title and one more", f.lines)
	}
}

func TestRuns(t *testing.T) {
	f := quietFeed(5)
	bs := add(f, "a", "b", "a")
	f.logged(entry(t, ntconsole.KindOutput, "out"))
	c := f.Add(Info{Title: "c"})
	r := bs[0].run
	if r != bs[1].run || r != bs[2].run || r == c.run || c.run.n != 1 {
		t.Fatal("not two runs: a b a, and c")
	}
	if r.n != 3 || r.title(0) != "a ×2, b" {
		t.Errorf("%d blocks titled %q", r.n, r.title(0))
	}
	if got := r.title(1); got != "a ×2" {
		t.Errorf("cut to one title: %q", got)
	}
	for _, step := range []struct {
		i    int
		s    State
		want State
	}{{0, Skipped, Skipped}, {0, Done, Done}, {1, Failed, Failed}, {2, Running, Running}, {2, Done, Failed}, {1, None, Done}} {
		setState(bs[step.i], step.s)
		if got := r.state(); got != step.want {
			t.Errorf("after block %d is %v, the run is %v, want %v", step.i, step.s, got, step.want)
		}
	}
	bs[1].Update(func(i *Info) { i.Title = "d" })
	if got := r.title(0); got != "a ×2, d" {
		t.Errorf("after b becomes d: %q", got)
	}
	fmt.Fprint(c, "over the limit\n")
	if r.n != 2 || r.first != bs[1].id || r.title(0) != "a, d" || r.states[Done] != 1 {
		t.Errorf("after the first a is dropped: %d blocks from %d, %q, %d done", r.n, r.first, r.title(0), r.states[Done])
	}
	// A title keeps its place when it alone changes.
	bs[2].Update(func(i *Info) { i.Title = "e" })
	if got := r.title(0); got != "e, d" {
		t.Errorf("after a becomes e: %q", got)
	}
}

// entry is an Entry as the log would make it.
func entry(t *testing.T, k ntconsole.Kind, text string) ntconsole.Entry {
	t.Helper()
	l := ntconsole.NewLog(1)
	if k == ntconsole.KindRemote {
		l.AddMarked(k, "⇢ ", text)
	} else {
		l.Add(k, text)
	}
	return l.Entries()[0]
}

func TestLogged(t *testing.T) {
	f := quietFeed(0)
	f.logged(entry(t, ntconsole.KindEcho, "> build"))
	f.logged(entry(t, ntconsole.KindOutput, "one"))
	f.logged(entry(t, ntconsole.KindError, "two"))
	f.Add(Info{Title: "maps"})
	f.logged(entry(t, ntconsole.KindOutput, "three"))
	f.logged(entry(t, ntconsole.KindRemote, "x"))
	f.logged(entry(t, ntconsole.KindOutput, "four"))
	var got []string
	bs := f.Blocks()
	for _, b := range bs {
		got = append(got, b.Info().Title+"|"+b.Text())
	}
	want := []string{"|> build", "|one\ntwo", "maps|", "|three", "|⇢ x", "|four"}
	if !slices.Equal(got, want) {
		t.Fatalf("blocks %q, want %q", got, want)
	}
	if r := bs[1].text[1].line[0].Role; r != ntconsole.RoleError {
		t.Errorf("an error has role %d", r)
	}
	if r := bs[0].text[0].line[0].Role; r != ntconsole.RoleEcho {
		t.Errorf("an entered line has role %d", r)
	}
	if m := bs[4].text[0].mark; m != len("⇢ ") {
		t.Errorf("the remote line's mark is %d bytes", m)
	}
	// Once the block that output goes to is gone, output starts another.
	f.clear()
	f.logged(entry(t, ntconsole.KindOutput, "five"))
	if bs := f.Blocks(); len(bs) != 1 || bs[0].Text() != "five" {
		t.Errorf("after clearing, %d blocks", len(bs))
	}
	if bs[5].Text() != "" {
		t.Error("a cleared block has text")
	}
}

func TestAt(t *testing.T) {
	f := quietFeed(3)
	bs := add(f, "a", "b", "c", "d")
	for i, b := range bs {
		want := b
		if i == 0 {
			want = nil // dropped
		}
		if got := f.at(b.id); got != want {
			t.Errorf("at(%d) is not block %d", b.id, i)
		}
	}
	if f.at(bs[3].id+1) != nil || quietFeed(0).at(0) != nil {
		t.Error("a block that was never added")
	}
}

// What wakes the program may look at the feed.
func TestWakesOutsideLock(t *testing.T) {
	var f *Feed
	wakes := 0
	f = newFeed(0, func() { f.Blocks(); wakes++ })
	within(t, 5*time.Second, "waking the program", func() {
		b := f.Add(Info{Title: "x"})
		fmt.Fprint(b, "a")
		b.Append(ntconsole.Line{{Text: "b"}})
		b.Replace()
		setState(b, Done)
		f.clear()
	})
	if wakes != 6 {
		t.Errorf("woken %d times by 6 changes", wakes)
	}
}

// A panic in the function given to Update does not leave the feed locked.
func TestUpdatePanics(t *testing.T) {
	f := quietFeed(0)
	b := f.Add(Info{Title: "x"})
	func() {
		defer func() { _ = recover() }()
		b.Update(func(*Info) { panic("mine") })
	}()
	within(t, 5*time.Second, "using the feed after a panic", func() { f.Blocks() })
}

func TestFeedRace(t *testing.T) {
	f := quietFeed(50)
	within(t, 30*time.Second, "eight goroutines", func() {
		var wg sync.WaitGroup
		for g := range 8 {
			wg.Go(func() {
				for i := range 200 {
					b := f.Add(Info{Title: fmt.Sprint("job ", g)})
					fmt.Fprintf(b, "line %d\npart", i)
					b.Update(func(i *Info) { i.State, i.Note = Done, "ok" })
					b.Replace(ntconsole.Line{{Text: "new"}})
					for _, o := range f.Blocks() {
						_, _ = o.Text(), o.Info()
					}
				}
			})
		}
		wg.Wait()
	})
	total := 0
	for _, b := range f.blocks {
		total += b.cost()
	}
	if total != f.lines || total > 50 {
		t.Errorf("%d lines held, counted as %d, with a limit of 50", total, f.lines)
	}
}
