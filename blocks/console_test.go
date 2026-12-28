// Copyright (c) 2026 Neomantra Corp.

package blocks

import (
	"errors"
	"fmt"
	"io"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"

	"nimbleterminal.dev/ntconsole"
)

func newConOf(t testing.TB, w, h int, opts ntconsole.Options) *Console {
	t.Helper()
	opts.Prompt = "> "
	c, err := New(opts)
	if err != nil {
		t.Fatal(err)
	}
	if w > 0 {
		c.SetSize(w, h, nil)
	}
	return c
}

func newCon(t testing.TB, w, h int) *Console {
	t.Helper()
	return newConOf(t, w, h, ntconsole.Options{})
}

// rows is what the console draws, without trailing spaces.
func rows(c *Console) []string {
	return rowsOf(c.Screen(), c.w, c.h)
}

func rowsOf(s ntconsole.Screen, w, h int) []string {
	var out []string
	for _, l := range ntconsole.Layout(s, w, h) {
		out = append(out, strings.TrimRight(l.Text(), " "))
	}
	return out
}

func wantRows(t *testing.T, c *Console, want string) {
	t.Helper()
	if got := strings.Join(rows(c), "\n"); got != want {
		t.Errorf("drawn:\n%s\nwant:\n%s", got, want)
	}
}

var codes = map[string]rune{
	"enter": ntconsole.KeyEnter, "tab": ntconsole.KeyTab, "backspace": ntconsole.KeyBackspace, "esc": ntconsole.KeyEsc,
	"up": ntconsole.KeyUp, "down": ntconsole.KeyDown, "left": ntconsole.KeyLeft, "right": ntconsole.KeyRight,
	"home": ntconsole.KeyHome, "end": ntconsole.KeyEnd, "pgup": ntconsole.KeyPgUp, "pgdown": ntconsole.KeyPgDown,
}

// key is the Key with a name, as in "ctrl+t".
func key(name string) ntconsole.Key {
	var k ntconsole.Key
	for {
		mod, rest, ok := strings.Cut(name, "+")
		if !ok || rest == "" {
			break
		}
		k.Mod |= map[string]ntconsole.Mod{"ctrl": ntconsole.ModCtrl, "alt": ntconsole.ModAlt, "shift": ntconsole.ModShift}[mod]
		name = rest
	}
	if c, ok := codes[name]; ok {
		k.Code = c
		return k
	}
	k.Code = []rune(name)[0]
	if k.Mod == 0 {
		k.Text = name
	}
	return k
}

// press sends keys by name, and reports whether the console used the last.
func press(c *Console, names ...string) (used bool) {
	for _, n := range names {
		used = c.Update(key(n))
	}
	return used
}

func typeText(c *Console, s string) {
	for _, r := range s {
		c.Update(ntconsole.Key{Code: r, Text: string(r)})
	}
}

func enter(c *Console, line string) {
	typeText(c, line)
	press(c, "enter")
}

// command adds a command.
func command(t *testing.T, c *Console, name string, run func(*ntconsole.Ctx) error) {
	t.Helper()
	if err := c.Registry.Register(ntconsole.Command{Name: name, Run: func(ctx *ntconsole.Ctx, _ ntconsole.Invocation) error {
		return run(ctx)
	}}); err != nil {
		t.Fatal(err)
	}
}

func TestConsoleShowsLogAndBlocks(t *testing.T) {
	c := newCon(t, 32, 7)
	c.Log.Add(ntconsole.KindEcho, "> /build all")
	fillSampleBlocks(c.Feed)
	wantRows(t, c, sampleNormal+"\n>")
	if s := c.Screen(); !s.Following || len(s.Log) != 6 {
		t.Errorf("following %v, %d rows", s.Following, len(s.Log))
	}
	// The newest rows show when not all fit.
	c.SetSize(32, 4, nil)
	all := strings.Split(sampleNormal, "\n")
	wantRows(t, c, strings.Join(all[3:], "\n")+"\n>")
	c.SetSize(32, 9, nil)
	wantRows(t, c, "\n\n"+sampleNormal+"\n>")
}

type failStore struct{ ntconsole.Store }

func (failStore) Load() ([]string, error) { return nil, errors.New("disk on fire") }

func TestLoadErrorShows(t *testing.T) {
	c, err := New(ntconsole.Options{Store: failStore{ntconsole.NewMemoryStore()}, Prompt: "> "})
	if err == nil || c == nil {
		t.Fatalf("New = %v, %v; want a console and the error", c, err)
	}
	c.SetSize(40, 3, nil)
	wantRows(t, c, "\nhistory: disk on fire\n>")
}

func TestPendingBelowBlocks(t *testing.T) {
	c := newCon(t, 20, 5)
	fmt.Fprint(c.Ctx().Out, "50%")
	c.Feed.Add(Info{Title: "maps"})
	wantRows(t, c, "\n\n  maps\n50%\n>")
	fmt.Fprint(c.Ctx().Out, "\n")
	wantRows(t, c, "\n\n  maps\n50%\n>")
	if bs := c.Feed.Blocks(); len(bs) != 2 || bs[1].Text() != "50%" {
		t.Errorf("%d blocks", len(bs))
	}
}

func TestDetailKey(t *testing.T) {
	c := newCon(t, 32, 9)
	bs := fillSampleBlocks(c.Feed)
	for _, want := range []Detail{Verbose, Summary, Normal} {
		if !press(c, "ctrl+t") {
			t.Error("ctrl+t is not used")
		}
		if got := c.Detail(); got != want {
			t.Errorf("detail %v, want %v", got, want)
		}
	}
	bs[0].hand, bs[1].hand, bs[0].run.open = 1, -1, true
	c.SetDetail(Normal) // no change
	if !c.IsOpen(bs[0]) || c.IsOpen(bs[1]) {
		t.Error("choosing the level it is at forgets what was opened by hand")
	}
	c.SetDetail(Verbose)
	c.SetDetail(Normal)
	if c.IsOpen(bs[0]) || !c.IsOpen(bs[1]) || bs[0].run.open {
		t.Error("another level keeps what was opened by hand")
	}
	c.SetDetail(77)
	if got := c.Detail(); got != Normal {
		t.Errorf("a level that does not exist gives %v", got)
	}
	c.Keys.Detail = ntconsole.Binding{"alt+d"}
	press(c, "ctrl+t")
	if got := c.Detail(); got != Normal {
		t.Errorf("ctrl+t still changes the detail, to %v", got)
	}
	press(c, "alt+d")
	if got := c.Detail(); got != Verbose {
		t.Errorf("the new key gives %v", got)
	}
}

func TestIsOpen(t *testing.T) {
	c := newCon(t, 32, 9)
	bs := fillSampleBlocks(c.Feed)
	c.SetDetail(Summary)
	if c.IsOpen(bs[1]) {
		t.Error("open under a closed shared row")
	}
	c.SetDetail(Verbose)
	if !c.IsOpen(bs[1]) {
		t.Error("closed at Verbose")
	}
	c.Clear()
	if c.IsOpen(bs[1]) || c.IsOpen(nil) || c.IsOpen(newCon(t, 9, 9).Feed.Add(Info{})) {
		t.Error("a block that is not in the feed is open")
	}
}

func TestReservedFirst(t *testing.T) {
	c := newConOf(t, 32, 9, ntconsole.Options{Reserved: ntconsole.Actions{{ID: "x", Keys: []string{"ctrl+t", "pgup", "ctrl+o"}, Disabled: "not now"}}})
	for _, k := range []string{"ctrl+t", "pgup", "ctrl+o"} {
		if press(c, k) {
			t.Errorf("%s is the program's, but was used", k)
		}
	}
	if c.Detail() != Normal || c.Busy() {
		t.Error("a key of the program's did something")
	}
}

func TestUnsized(t *testing.T) {
	c := newCon(t, 0, 0)
	c.Log.Add(ntconsole.KindOutput, "out")
	c.Feed.Add(Info{Title: "maps"})
	typeText(c, "hi")
	press(c, "pgup", "ctrl+t", "ctrl+home")
	s := c.Screen()
	if s.Log != nil || !s.Following || s.Prompt.Text() != "> hi" {
		t.Errorf("before SetSize: %d rows, following %v, prompt %q", len(s.Log), s.Following, s.Prompt.Text())
	}
}

func TestClearCommand(t *testing.T) {
	c := newConOf(t, 32, 9, ntconsole.Options{Slash: true})
	empty := func(how string) {
		t.Helper()
		if b, e := len(c.Feed.Blocks()), len(c.Log.Entries()); b != 0 || e != 0 {
			t.Errorf("after %s: %d blocks, %d log lines", how, b, e)
		}
	}
	fillSampleBlocks(c.Feed)
	c.Log.Add(ntconsole.KindOutput, "out")
	enter(c, "/clear")
	empty("/clear")
	fillSampleBlocks(c.Feed)
	c.Log.Add(ntconsole.KindOutput, "out")
	c.Clear()
	empty("Clear")
	wantRows(t, c, strings.Repeat("\n", 8)+">")
}

func TestRunFromCommand(t *testing.T) {
	c := newConOf(t, 32, 9, ntconsole.Options{Slash: true})
	command(t, c, "all", func(ctx *ntconsole.Ctx) error {
		c.Clear()
		b := c.Feed.Add(Info{Title: "maps", State: Running})
		c.SetDetail(Verbose)
		c.IsOpen(b)
		fmt.Fprintln(b, "text")
		fmt.Fprintln(ctx.Out, "out")
		return nil
	})
	within(t, 2*time.Second, "a command that uses the console", func() { enter(c, "/all") })
	wantRows(t, c, "\n\n\n\n\n▾ … maps\n  text\nout\n>")
}

// What Run runs goes to blocks too, and its echo keeps its mark on every row.
func TestRemoteLine(t *testing.T) {
	c := newConOf(t, 12, 6, ntconsole.Options{Slash: true})
	c.Run("one two three")
	wantRows(t, c, "\n\n\n⇢ one two\n⇢ three\n>")
}

func TestTinySizes(t *testing.T) {
	within(t, 20*time.Second, "drawing tiny consoles", func() {
		for w := range 10 {
			for h := range 4 {
				for _, f := range []*ntconsole.Frame{nil, {Title: "x"}} {
					for _, d := range []Detail{Normal, Summary, Verbose} {
						c := newConOf(t, 0, 0, ntconsole.Options{Slash: true})
						c.SetSize(w, h, f)
						fillSampleBlocks(c.Feed)
						c.Log.Add(ntconsole.KindOutput, "日本語 out")
						c.SetDetail(d)
						for _, k := range []string{"pgup", "/", "pgdown", "ctrl+home", "ctrl+o", "up", "right", "down", "shift+up", "esc"} {
							press(c, k)
							out := ntconsole.LayoutFramed(c.Screen(), w, h, f)
							if len(out) != h {
								t.Errorf("%d×%d: %d rows", w, h, len(out))
							}
							for _, l := range out {
								if got := ansi.StringWidth(l.Text()); got > w {
									t.Errorf("%d×%d after %s: a row of %d: %q", w, h, k, got, l.Text())
								}
							}
						}
					}
				}
			}
		}
	})
}

// fillLines gives c n lines: in blocks of 100 or, with one set, in one block.
func fillLines(c *Console, n int, one bool) {
	line := strings.Repeat("some words ", 9)
	var b *Block
	for i := range n {
		if b == nil || !one && i%100 == 0 {
			b = c.Feed.Add(Info{Title: fmt.Sprint("step ", i), State: Done, Open: true})
		}
		fmt.Fprintln(b, line)
	}
}

// frameAllocs is the allocations of a frame.
func frameAllocs(c *Console) float64 {
	c.Screen()
	return testing.AllocsPerRun(20, func() { c.Screen() })
}

func TestFrameAllocs(t *testing.T) {
	for _, d := range []Detail{Normal, Summary, Verbose} {
		for _, one := range []bool{false, true} {
			var got [2]float64
			for i, n := range []int{100, 9800} {
				c := newConOf(t, 100, 30, ntconsole.Options{LogMax: 20000})
				fillLines(c, n, one)
				c.SetDetail(d)
				got[i] = frameAllocs(c)
			}
			if got[1] > got[0]+4 { // a shared row that is cut has a span more, for its …
				t.Errorf("%v, in one block %v: a frame makes %v allocations with 100 lines and %v with 9,800", d, one, got[0], got[1])
			}
		}
	}
}

func TestLongLineWrappedOnce(t *testing.T) {
	c := newCon(t, 100, 30)
	b := c.Feed.Add(Info{Title: "bundle.js", Open: true})
	fmt.Fprint(b, strings.Repeat("some code; ", 1<<20/11))
	other := c.Feed.Add(Info{Title: "other"})
	c.Screen()
	const frames = 50
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	for range frames {
		fmt.Fprint(other, "x")
		c.Screen()
	}
	runtime.ReadMemStats(&after)
	if per := (after.TotalAlloc - before.TotalAlloc) / frames; per > 256<<10 {
		t.Errorf("a frame allocates %d KB with a line of a megabyte in view", per>>10)
	}
	if !strings.Contains(strings.Join(rows(c), "\n"), "some code; some code;") {
		t.Error("the line is not in view")
	}
}

func TestScreenRace(t *testing.T) {
	c := newCon(t, 60, 12)
	stop := make(chan struct{})
	done := make(chan struct{})
	for i := range 4 {
		c.Ctx().Go(func(w io.Writer) {
			defer func() { done <- struct{}{} }()
			for n := 0; ; n++ {
				select {
				case <-stop:
					return
				default:
				}
				fmt.Fprintf(w, "line %d\npart", n)
				b := c.Feed.Add(Info{Title: fmt.Sprint("job ", i), State: Running, Open: true})
				fmt.Fprintln(b, "text")
				b.Update(func(i *Info) { i.State = Done })
			}
		})
	}
	within(t, 10*time.Second, "500 frames", func() {
		for i := range 500 {
			c.Screen()
			switch i % 50 {
			case 10:
				press(c, "pgup")
			case 20:
				press(c, "ctrl+t")
			case 30:
				c.SetSize(40+i%30, 12, nil)
			case 40:
				c.Clear()
			}
		}
		close(stop)
		for range 4 {
			<-done
		}
	})
}

// blocked starts fn while the feed is locked, gives it time to get as far as it
// can, and then lets it go on together with then, which most often gets the
// feed first. It returns when both are done.
func blocked(t *testing.T, c *Console, fn, then func()) {
	t.Helper()
	within(t, 10*time.Second, "two goroutines", func() {
		done := make(chan struct{})
		c.Feed.mu.Lock()
		go func() { defer close(done); fn() }()
		time.Sleep(2 * time.Millisecond)
		c.Feed.mu.Unlock()
		then()
		<-done
	})
}

// What is written while the console is cleared shows, if the log has it.
func TestWriteDuringClear(t *testing.T) {
	c := newCon(t, 32, 6)
	shown := func(line string) bool {
		return slices.ContainsFunc(c.Feed.Blocks(), func(b *Block) bool { return b.Text() == line })
	}
	for i := range 20 {
		line := fmt.Sprint("line ", i)
		blocked(t, c, c.Clear, func() { c.Log.Add(ntconsole.KindOutput, line) })
		if len(c.Log.Entries()) > 0 && !shown(line) {
			t.Fatalf("the log holds %q, which does not show", line)
		}
	}
	// Between the feed and the log.
	wake := c.Feed.wake
	c.Feed.wake = func() { c.Feed.wake = wake; c.Log.Add(ntconsole.KindOutput, "between") }
	c.Clear()
	if !shown("between") {
		t.Error("a line written while the console was cleared does not show")
	}
}

// A line that ends while a frame is made is drawn once.
func TestLineEndsDuringFrame(t *testing.T) {
	c := newCon(t, 32, 6)
	w := c.Log.Writer(ntconsole.KindOutput)
	busy, free := make(chan struct{}), make(chan struct{})
	c.Log.Observe(func(e ntconsole.Entry) {
		if e.Text == "busy" { // the log is locked until free
			busy <- struct{}{}
			<-free
		}
	})
	for range 20 {
		c.Clear()
		fmt.Fprint(w, "working")
		go c.Log.Add(ntconsole.KindOutput, "busy")
		<-busy
		var got []string
		within(t, 10*time.Second, "a frame", func() {
			done := make(chan struct{})
			go func() { defer close(done); got = rows(c) }()
			time.Sleep(2 * time.Millisecond) // it waits for the log
			c.Feed.mu.Lock()
			free <- struct{}{}
			time.Sleep(2 * time.Millisecond) // it has the unfinished lines, and waits for the feed
			c.Feed.mu.Unlock()
			fmt.Fprintln(w, " done")
			<-done
		})
		if n := strings.Count(strings.Join(got, "\n"), "working"); n != 1 {
			t.Fatalf("drawn %d times:\n%s", n, strings.Join(got, "\n"))
		}
	}
}

// The Screen a program is given does not change under it.
func TestScreenIsACopy(t *testing.T) {
	c := newCon(t, 32, 8)
	bs := fillSampleBlocks(c.Feed)
	s := c.Screen()
	want := rowsOf(s, 32, 8)
	bs[1].Replace()
	c.Screen()
	fmt.Fprintln(bs[2], "more")
	c.SetSize(20, 8, nil)
	c.Screen()
	if got := rowsOf(s, 32, 8); !slices.Equal(got, want) {
		t.Errorf("a Screen changed from %q to %q", want, got)
	}
}
