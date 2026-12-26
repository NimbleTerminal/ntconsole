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
	dirty := Info{Title: "a\r\nb\x1b[31m", Note: "x\ny"}
	check := func(how string, b *Block) {
		t.Helper()
		if i := b.Info(); i.Title != "a b" || i.Note != "x y" {
			t.Errorf("by %s: title %q, note %q", how, i.Title, i.Note)
		}
	}
	check("Add", f.Add(dirty))
	b := f.Add(Info{Title: "x"})
	b.Update(func(i *Info) { *i = dirty })
	check("Update", b)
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

func TestLimitDropsWholeBlocks(t *testing.T) {
	f := quietFeed(10)
	old := f.Add(Info{Title: "old"})
	fmt.Fprint(old, "1\n2\n3\n") // 4 lines with its title
	big := f.Add(Info{Title: "big"})
	fmt.Fprint(big, strings.Repeat("x\n", 7)) // 8 more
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
	if old.Info().State != None || f.lines != 8 {
		t.Errorf("a block that is gone changed: %+v, %d lines held", old.Info(), f.lines)
	}

	fmt.Fprint(big, strings.Repeat("y\n", 5)) // 13 lines by itself
	wantText(t, big, strings.Repeat("x\n", 4)+strings.TrimSuffix(strings.Repeat("y\n", 5), "\n"))
	if big.lost != 3 || big.base != 3 || f.lines != 10 {
		t.Errorf("lost %d, first line %d, %d lines held; want 3, 3, 10", big.lost, big.base, f.lines)
	}
	big.Replace(ntconsole.Line{{Text: "new"}})
	if big.lost != 0 || big.base != 12 || f.lines != 2 {
		t.Errorf("replaced: lost %d, first line %d, %d lines held; want 0, 12, 2", big.lost, big.base, f.lines)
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
