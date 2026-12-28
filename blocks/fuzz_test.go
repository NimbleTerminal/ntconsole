// Copyright (c) 2026 Neomantra Corp.

package blocks

import (
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/charmbracelet/x/ansi"

	"nimbleterminal.dev/ntconsole"
	"nimbleterminal.dev/ntconsole/internal/askcheck"
	"nimbleterminal.dev/ntconsole/internal/cells"
)

// feed turns fuzz bytes into choices, as the core's targets do.
type feed struct{ b []byte }

func (d *feed) next() int {
	if len(d.b) == 0 {
		return 0
	}
	c := d.b[0]
	d.b = d.b[1:]
	return int(c)
}

const maxText = 47

func (d *feed) text() string {
	n := min(d.next()%(maxText+1), len(d.b))
	s := string(d.b[:n])
	d.b = d.b[n:]
	return s
}

// key is a named key, a ctrl chord, alt+up, typed text or a paste.
func (d *feed) key() ntconsole.Key {
	switch d.next() % 6 {
	case 0, 1:
		return ntconsole.Key{Code: ntconsole.KeyEnter - rune(d.next()%13), Mod: [...]ntconsole.Mod{0, 0, 0, ntconsole.ModShift, ntconsole.ModCtrl}[d.next()%5]}
	case 2:
		return ntconsole.Key{Code: rune('a' + d.next()%26), Mod: ntconsole.ModCtrl}
	case 3:
		return ntconsole.Key{Code: ntconsole.KeyUp, Mod: ntconsole.ModAlt}
	case 4:
		s := d.text()
		if s == "" {
			return ntconsole.Key{} // one without a name, such as shift by itself
		}
		r, _ := utf8.DecodeRuneInString(s)
		return ntconsole.Key{Code: r, Text: s}
	}
	return ntconsole.Key{Paste: true, Text: d.text()}
}

// aboutBits, where a role would be, says that an Info has an About.
const aboutBits = 10

func (d *feed) info() Info {
	i := Info{Title: d.text(), Note: d.text()}
	b := d.next()
	i.State, i.Open, i.Role = State(b%8), b&8 != 0, ntconsole.Role(b>>4)
	if b>>4 == aboutBits {
		i.About, i.Role = d.text(), ntconsole.RoleNormal
	}
	if i.Role == ntconsole.RoleCursor { // a program that asks for a second cursor gets one
		i.Role = ntconsole.RoleNormal
	}
	return i
}

func (d *feed) lines() (ls []ntconsole.Line) {
	for range d.next() % 5 {
		ls = append(ls, ntconsole.Line{{Text: d.text(), Role: ntconsole.RoleAccent}, {Text: d.text()}})
	}
	return ls
}

// session writes the bytes that FuzzConsole reads, for seeds.
type session []byte

func lenText(s string) []byte {
	if len(s) > maxText {
		panic(fmt.Sprintf("a seed's text of %d bytes would be read as other operations", len(s)))
	}
	return append([]byte{byte(len(s))}, s...)
}

// keys presses keys by name; anything longer than a name is typed.
func (b session) keys(names ...string) session {
	for _, n := range names {
		k := key(n)
		mod := byte(slices.Index([]ntconsole.Mod{0, 1 << 7, 1 << 6, ntconsole.ModShift, ntconsole.ModCtrl}, k.Mod))
		switch _, named := codes[n[strings.LastIndex(n, "+")+1:]]; {
		case n == "alt+up":
			b = append(b, 0, 3)
		case named:
			b = append(b, 0, 0, byte(ntconsole.KeyEnter-k.Code), mod)
		case k.Mod == ntconsole.ModCtrl:
			b = append(b, 0, 2, byte(k.Code-'a'))
		default:
			b = append(append(b, 0, 4), lenText(n)...)
		}
	}
	return b
}

// mouse is an event ms after the last one.
func (b session) mouse(a ntconsole.MouseAction, x, y, ms int) session {
	return append(b, 2, byte(ms/4), byte(a), byte(x+2), byte(y+2))
}
func (b session) log(k ntconsole.Kind, s string) session {
	return append(append(b, 3, byte(k)), lenText(s)...)
}
func (b session) write(s string) session        { return append(append(b, 4, 0), lenText(s)...) }
func (b session) size(w, h int) session         { return append(b, 5, byte(w), byte(h), 0) }
func (b session) run(line string) session       { return append(append(b, 6), lenText(line)...) }
func (b session) detail(d Detail) session       { return append(b, 14, byte(d)) }
func (b session) taken() session                { return append(b, 7) }
func (b session) clear() session                { return append(b, 15, 0) }
func (b session) open(i int, open byte) session { return append(b, 13, byte(i), open) }

func (b session) add(title, note string, s State, open bool) session {
	return append(b, 8).info(title, note, s, open)
}
func (b session) about(title, about, note string, s State) session {
	return append(append(b, 8).info(title, note, s|aboutBits<<4, false), lenText(about)...)
}
func (b session) update(i int, title, note string, s State) session {
	return append(b, 12, byte(i)).info(title, note, s, false)
}
func (b session) info(title, note string, s State, open bool) session {
	flags := byte(s)
	if open {
		flags |= 8
	}
	return append(append(append(b, lenText(title)...), lenText(note)...), flags)
}
func (b session) text(i int, s string) session { return append(append(b, 9, byte(i)), lenText(s)...) }
func (b session) empty(i int) session          { return append(b, 11, byte(i), 0) }
func (b session) replace(i int, s string) session {
	return append(append(append(b, 11, byte(i), 1), lenText(s)...), 0)
}

// fuzzConsole is a console whose commands call it.
func fuzzConsole(bs *[]*Block, now func() time.Time) *Console {
	c, _ := New(ntconsole.Options{Prompt: "> ", Slash: true, LogMax: 12, HistoryMax: 5, Now: now, Reserved: ntconsole.Actions{{ID: "x", Keys: []string{"ctrl+x"}}}})
	c.OnText = func(ctx *ntconsole.Ctx, text string) { fmt.Fprint(ctx.Out, text) }
	for name, run := range map[string]func(ctx *ntconsole.Ctx, inv ntconsole.Invocation){
		"look": func(*ntconsole.Ctx, ntconsole.Invocation) { c.Browse() },
		"wipe": func(ctx *ntconsole.Ctx, _ ntconsole.Invocation) { fmt.Fprint(ctx.Out, "wiped"); c.Clear() },
		"more": func(*ntconsole.Ctx, ntconsole.Invocation) { c.SetDetail(c.Detail() + 1) },
		"use": func(ctx *ntconsole.Ctx, inv ntconsole.Invocation) {
			if b, ok := c.Marked(); ok {
				b.Update(func(i *Info) { i.State, i.Note = Running, inv.ArgLine })
				c.SetOpen(b, true)
			}
			*bs = append(*bs, c.Feed.Add(Info{Title: "used", Open: true}))
			ctx.Copy(inv.ArgLine)
		},
	} {
		if err := c.Registry.Register(ntconsole.Command{Name: name, Run: func(ctx *ntconsole.Ctx, inv ntconsole.Invocation) error {
			run(ctx, inv)
			return errors.New(name)
		}}); err != nil {
			panic(err)
		}
	}
	return c
}

// askBook, pressed and checkQuestion are in both fuzz tests, as they are all
// that needs ntconsole's types: internal/askcheck, which has the rest, cannot
// import it, being imported by the core's own tests.

// askBook keeps the books of the questions that c is asked.
func askBook(t *testing.T, c *Console, now func() time.Time) *askcheck.Book {
	return askcheck.New(t, now, func(text, body string, live func() bool, done func(string) error) {
		c.Ask(ntconsole.Question{Text: text, Body: body, Live: live, Done: done})
	})
}

// pressed is what the books need to know of k.
func (c *Console) pressed(k ntconsole.Key) askcheck.Key {
	_, scrolls := scrollKey(k, 1)
	a := askcheck.Key{Paste: k.Paste, Repeat: k.Repeat, Scrolls: scrolls}
	a.Esc = isKey(k, 0, ntconsole.KeyEsc)
	a.CtrlC = !k.Repeat && isKey(k, ntconsole.ModCtrl, 'c')
	_, reserved := c.reserved.Match(k)
	a.Elsewhere = reserved || c.Keys.Detail.Matches(k) || (a.Esc || a.CtrlC) && c.HasSelection() || k == ntconsole.Key{Repeat: k.Repeat}
	return a
}

// checkQuestion tells the books what a frame of s, w×h cells inside, shows of
// its question.
func checkQuestion(b *askcheck.Book, s ntconsole.Screen, w, h int) {
	var lines []string
	for _, l := range s.Question {
		lines = append(lines, l.Text())
	}
	b.Frame(lines, w, h, func(w, h, log int) (rows []string, marks []bool) {
		drawn := s
		if log > 0 {
			drawn = ntconsole.Screen{Question: s.Question, Following: true, Log: slices.Repeat([]ntconsole.Line{roomMark}, log)}
		}
		for _, l := range ntconsole.Layout(drawn, w, h) {
			rows = append(rows, l.Text())
			marks = append(marks, len(l) == 1 && l[0].Role == roomMark[0].Role)
		}
		return rows, marks
	})
}

// held is what a copy can have lines of: each line of text and each title held.
func (c *Console) held() (all []string) {
	c.Feed.mu.Lock()
	defer c.Feed.mu.Unlock()
	for _, b := range c.Feed.blocks {
		if b.titled {
			all = append(all, titleText(b.info.Title, b.info.About, b.info.Note), titleText(b.run.title(0), "", b.run.note()))
		}
		for i := range b.text {
			all = append(all, b.at(i).line.Text())
		}
	}
	return all
}

// checkFeed checks the feed's books.
func checkFeed(t *testing.T, f *Feed) {
	t.Helper()
	f.mu.Lock()
	defer f.mu.Unlock()
	lines, runs := 0, map[*run]int{}
	for i, b := range f.blocks {
		if b.gone || b.id != f.blocks[0].id+i {
			t.Fatalf("block %d has id %d, gone %v", i, b.id, b.gone)
		}
		lines += b.cost()
		if b.titled {
			if runs[b.run] == 0 && b.run.first != b.id {
				t.Fatalf("a run begins with block %d, not %d", b.id, b.run.first)
			}
			runs[b.run]++
		}
	}
	if lines != f.lines || lines > f.max && len(f.blocks) > 1 {
		t.Fatalf("%d lines held, counted as %d, of at most %d", lines, f.lines, f.max)
	}
	for r, n := range runs {
		states, titles := 0, 0
		for _, k := range r.states {
			states += k
		}
		for _, k := range r.titles {
			titles += k.n
		}
		if r.n != n || states != n || titles != n {
			t.Fatalf("a run of %d has n %d, %d states and %d titles", n, r.n, states, titles)
		}
	}
}

// checkConsole draws c as a program would and checks what is drawn. logged
// says that it holds only what was written to the log.
func checkConsole(t *testing.T, c *Console, book *askcheck.Book, w, h int, frame *ntconsole.Frame, logged bool) ntconsole.Screen {
	t.Helper()
	checkFeed(t, c.Feed)
	s := c.Screen()
	rows := ntconsole.LayoutFramed(s, w, h, frame)
	if len(rows) != h {
		t.Fatalf("%d rows, want %d", len(rows), h)
	}
	cursors := 0
	for y, l := range rows {
		width := 0
		for _, sp := range l {
			width += ansi.StringWidth(sp.Text)
			if sp.Role == ntconsole.RoleCursor {
				cursors++
			}
		}
		if text := l.Text(); width > w || strings.IndexFunc(text, unicode.IsControl) >= 0 {
			t.Fatalf("row %d is %d cells wide of %d: %q", y, width, w, text)
		}
	}
	if w > 0 && h > 0 && (frame == nil || !frame.Dim) && cursors != 1 {
		t.Fatalf("%d cursors drawn in %d×%d", cursors, w, h)
	}

	iw, ih := frame.Inner(w, h)
	if c.sized() {
		checkQuestion(book, s, iw, ih)
	} else {
		checkQuestion(book, s, 0, 0)
	}
	if !c.sized() {
		if len(s.Log) != 0 {
			t.Fatalf("%d rows before SetSize", len(s.Log))
		}
		return s
	}
	// Each row is drawn as one, as it is, but that two spans with characters
	// that join, which are cut apart, are cut together once both are marked.
	n := len(s.Log)
	for i, l := range ntconsole.Layout(ntconsole.Screen{Log: s.Log, Following: true}, iw, n+3)[:n+2] {
		want := ""
		if i >= 2 {
			for _, sp := range s.Log[i-2] {
				if cs := cells.Append(nil, sp.Text, 0, 0); len(cs) > 0 {
					text, _, _ := cells.Run(cs)
					want += text
				}
			}
		}
		if got := l.Text(); strings.TrimRight(got, " ") != strings.TrimRight(want, " ") {
			t.Fatalf("row %d of %q is drawn %q", i-2, want, got)
		}
	}
	// No row is blank while there are older ones.
	room := roomIn(s, iw, ih)
	if !s.Following {
		room--
	}
	d := c.frames[c.frame]
	if n > max(0, room) {
		t.Fatalf("%d rows in room for %d", n, room)
	}
	if n < room {
		v := c.begin()
		first, any := v.first()
		older := any && (n == 0 || d.rows[0].at != first || d.rows[0].a != v.row(first, 0).a)
		c.Feed.mu.Unlock()
		if !s.Following || older {
			t.Fatalf("%d rows in room for %d, following %v", n, room, s.Following)
		}
	}
	// The log is drawn as the core draws it.
	if plain := c.Model.Screen(); logged && s.Following && plain.Following && !c.hasMark() && !c.HasSelection() {
		want := ntconsole.Layout(plain, iw, ih)
		for y, l := range ntconsole.Layout(s, iw, ih) {
			if l.Text() != want[y].Text() {
				t.Fatalf("row %d of %d×%d is %q, the core draws %q", y, iw, ih, l.Text(), want[y].Text())
			}
		}
	}
	if text, ok := c.Selection(); ok {
		all := c.held()
		for _, l := range strings.Split(text, "\n") {
			if !slices.ContainsFunc(all, func(held string) bool { return strings.Contains(held, l) }) {
				t.Fatalf("selected %q, which is not held", l)
			}
		}
	}
	if b, ok := c.Marked(); ok != (b != nil) || ok && (b.gone || !c.Busy()) {
		t.Fatal("what is marked is not in the feed")
	}
	return s
}

func (b session) gone() session         { return append(b, 16, 1) }
func (b session) wait(ms int) session   { return append(b, 16, 2, byte(ms/4)) }
func (b session) held(n string) session { return append(append(b, 16, 3), session{}.keys(n)[1:]...) }
func (b session) hide() session         { return append(b, 16, 4) } // or shows again
func (b session) line(pace int, s string) session {
	return append(append(b, 16, 5, byte(pace)), lenText(s)...) // a key each pace ms
}

// ask asks a question, with a Live if live, and one whose Done asks it again if
// again.
func (b session) ask(text, body string, live bool) session { return b.asks(text, body, live, false) }
func (b session) askTwice(text, body string) session       { return b.asks(text, body, false, true) }

func (b session) asks(text, body string, live, again bool) session {
	var flags byte
	if live {
		flags |= 1
	}
	if again {
		flags |= 2
	}
	return append(append(append(append(b, 16, 0), lenText(text)...), lenText(body)...), flags)
}

// checkStill checks that output has not moved a view that is scrolled back and
// was drawn as was: it begins with the same row while that is held.
func checkStill(t *testing.T, c *Console, was *drawn) {
	t.Helper()
	now := c.frames[c.frame].rows
	if len(was.rows) == 0 || len(now) == 0 || was.rows[0].at.block == pendingBlock {
		return
	}
	v := c.begin()
	at, _ := v.resolve(was.rows[0].at)
	c.Feed.mu.Unlock()
	if want := was.rows[0]; at == want.at && (now[0].at != at || now[0].a != want.a) {
		t.Fatalf("the view began with byte %d of %v, now with byte %d of %v", want.a, want.at, now[0].a, now[0].at)
	}
}

// FuzzConsole plays a session: keys, mouse, output, blocks and their changes,
// and questions, which nobody may answer unseen or by accident.
func FuzzConsole(f *testing.F) {
	sample := func(d Detail) session {
		return session{}.size(32, 8).detail(d).log(ntconsole.KindEcho, "> /build all").
			add("fetch sprites", "0.4 s", Done, false).text(0, "hidden\n").
			add("compile maps", "2.1 s", Failed, true).text(1, "hall-2.txt: no way out\n").
			add("pack sounds", "61%", Running, false).text(2, "hidden\n")
	}
	for _, s := range hostile {
		f.Add([]byte(session{}.size(12, 9).add(s, s, Running, true).text(0, s).log(ntconsole.KindOutput, s).write(s).
			replace(0, s).run("/use "+s).keys("ctrl+o", "right", "shift+up", "ctrl+c").size(5, 5)))
	}
	// What a block is about, cut and whole, copied, shared, and changed.
	for _, s := range append([]string{"the big lamp by the window"}, hostile...) {
		f.Add([]byte(session{}.size(20, 8).about("move", s, "61%", Running).about("move", s, "", Done).keys("ctrl+o", "ctrl+c").taken().
			mouse(ntconsole.MousePress, 2, 6, 1000).mouse(ntconsole.MouseDrag, 19, 6, 0).mouse(ntconsole.MouseRelease, 19, 6, 0).taken().
			size(40, 8).detail(Summary).open(0, 1).update(0, "move", "", Failed).size(9, 8)))
	}
	for d := range numDetails {
		b := sample(d)
		f.Add([]byte(slices.Clone(b).keys("ctrl+o", "up", "right", "right", "shift+down", "esc", "esc", "left", "esc", "esc")))
		f.Add([]byte(slices.Clone(b).mouse(ntconsole.MousePress, 6, 3, 1000).mouse(ntconsole.MouseDrag, 9, 5, 0).mouse(ntconsole.MouseRelease, 9, 5, 0).
			mouse(ntconsole.MousePress, 6, 5, 1000).mouse(ntconsole.MouseRelease, 6, 5, 0).mouse(ntconsole.MousePress, 6, 5, 100)))
		f.Add([]byte(slices.Clone(b).open(2, 1).open(0, 1).keys("ctrl+t", "pgup", "shift+up", "ctrl+t", "ctrl+home").size(9, 6).keys("ctrl+t", "pgdown").size(40, 20)))
	}
	// Scrolled back while blocks leave the feed, and while the size changes.
	back := session{}.size(20, 6)
	for i := range 3 {
		back = back.add(fmt.Sprint("step ", i), "", Done, true).text(i, "one two three four\nfive\nsix\n")
	}
	back = back.keys("pgup", "shift+up")
	f.Add([]byte(slices.Clone(back).text(2, "seven\neight\n").add("step 3", "", Running, true).text(3, "a\nb\nc\n").keys("pgdown")))
	f.Add([]byte(slices.Clone(back).keys("ctrl+o", "up", "up", "enter", "down", "right", "down", "down", "enter", "right", "ctrl+c")))
	f.Add([]byte(slices.Clone(back).mouse(ntconsole.MousePress, 5, 2, 1000).mouse(ntconsole.MouseDrag, 9, 9, 0).taken().taken().
		mouse(ntconsole.MouseRelease, 9, 9, 0).mouse(ntconsole.MousePress, 5, 2, 1000).mouse(ntconsole.MouseRelease, 5, 2, 0).
		mouse(ntconsole.MousePress, 5, 2, 100).mouse(ntconsole.MouseRelease, 5, 2, 0).mouse(ntconsole.MousePress, 5, 2, 100).taken()))
	f.Add([]byte(slices.Clone(back).text(1, "more\n").log(ntconsole.KindOutput, "after").text(1, "and more\n").write("not over").text(2, "x\n").write(" yet\n")))
	f.Add([]byte(session{}.size(20, 6).log(ntconsole.KindOutput, "one\ntwo").write("a line that goes on and on, over many rows").
		keys("shift+up", "shift+up").write(" and on\n").log(ntconsole.KindOutput, "later\nlater").keys("ctrl+home").write("again").write(" and\n")))
	f.Add([]byte(slices.Clone(back).size(9, 6).size(40, 20).size(12, 5).mouse(ntconsole.MouseWheelDown, 3, 2, 0).keys("ctrl+o", "ctrl+t")))
	// What is selected, or marked, is dropped, replaced, renamed or cleared.
	for _, begin := range []session{
		sample(Normal).mouse(ntconsole.MousePress, 6, 3, 1000).mouse(ntconsole.MouseDrag, 9, 5, 0),
		sample(Normal).keys("ctrl+o", "up", "right"), sample(Summary).keys("ctrl+o"), sample(Normal).keys("ctrl+o", "x"),
	} {
		f.Add([]byte(slices.Clone(begin).text(2, "a\nb\nc\nd\n").text(2, "e\nf\ng\nh\n").text(2, "i\nj\n")))
		f.Add([]byte(slices.Clone(begin).replace(1, "new").text(1, "more\n")))
		f.Add([]byte(slices.Clone(begin).text(1, "a\nb\nc\nd\ne\nf\ng\nh\n").text(1, "i\nj\nk\nl\nm\nn\n").keys("up", "up", "ctrl+home")))
		f.Add([]byte(slices.Clone(begin).update(1, "pack", "0.1 s", Done).update(2, "pack", "", Failed).keys("ctrl+c")))
		f.Add([]byte(slices.Clone(begin).clear().log(ntconsole.KindOutput, "after").keys("up", "enter")))
	}
	f.Add([]byte(session{}.size(20, 6).add("", "", 0, false).text(0, "a\nb\n").keys("ctrl+o", "shift+down").empty(0)))
	// A line written in several roles, that cut a control sequence and a character.
	red := Failed | State(ntconsole.RoleError)<<4
	f.Add([]byte(session{}.size(12, 9).add("x", "", Running, true).text(0, "one \x1b[3").update(0, "x", "", red).text(0, "1mtwo\xe6").
		update(0, "x", "", Done).text(0, "\xbc\xa2 three four\n").update(0, "x", "", red).text(0, "five")))
	// A mark that leaves one cell, and text that joins it.
	for _, s := range []string{"日a", "\ufe0f  d", "\ufe0fab"} {
		f.Add([]byte(session{}.size(3, 9).run(s).size(4, 9)))
	}
	f.Add([]byte(sample(Normal).keys("ctrl+o", "up").keys("/use it").keys("enter").run("/look").keys("down").run("/more").run("/wipe").run("/look")))
	// A question of more rows than fit, asked while browsing: answered too
	// soon, then unread, then read to its end and answered.
	long := "a\nb\nc\nd\ne\nf\ng\nh\ni\nj"
	asked := sample(Normal).keys("ctrl+o", "up").ask("Delete?", long, false)
	f.Add([]byte(slices.Clone(asked).keys("y").wait(500).keys("y", "pgdown").wait(500).keys("y", "ctrl+end", "y")))
	f.Add([]byte(slices.Clone(asked).keys("y", "alt+up").wait(500).keys("enter").held("y").keys("ctrl+end").held("esc").keys("y")))
	f.Add([]byte(slices.Clone(asked).keys("esc").wait(500).keys("esc").askTwice("Again?", "").wait(500).keys("n", "y").wait(500).keys("y")))
	// A key 300 ms in starts the 400 ms again.
	f.Add([]byte(sample(Normal).ask("Delete?", "", false).wait(300).keys("x").wait(300).keys("y").wait(500).keys("y")))
	// Lines of text, typed long after the question was first drawn.
	for _, line := range []string{"try again", "why is that", "only the lamp", "/play"} {
		f.Add([]byte(sample(Normal).ask("Delete?", "", false).wait(1000).line(80, line).wait(500).keys("y")))
	}
	// Other keys after the wait: one held, and one before its end shows.
	f.Add([]byte(slices.Clone(asked).wait(500).keys("y", "ctrl+end", "y").wait(500).held("y").keys("y").wait(500).keys("alt+up", "y").wait(500).keys("y")))
	// The key that ended it, held down, with a block marked.
	f.Add([]byte(sample(Normal).keys("ctrl+o", "up").ask("Delete?", "", false).wait(500).keys("esc").held("esc").held("esc").keys("esc")))
	f.Add([]byte(sample(Normal).keys("ctrl+o", "up").ask("Delete?", "", false).ask("Two?", "", false).keys("ctrl+c").held("ctrl+c").wait(500).keys("y").held("y").keys("y")))
	// Without a size for a while, as when the console is hidden.
	f.Add([]byte(sample(Normal).ask("Delete?", "", false).wait(1000).hide().size(0, 0).wait(1000).size(32, 8).hide().
		wait(12).keys("y").wait(500).keys("y")))
	// Scrolled back: gone by its Live, with one waiting
	// behind it, and asked while the console is hidden.
	f.Add([]byte(sample(Verbose).keys("pgup").ask("One?", "", true).ask("Two?", "", true).wait(500).keys("ctrl+c").
		wait(500).gone().keys("y").wait(500).keys("y").ask("Three?", "", true).gone().keys("alt+up", "y")))
	f.Add([]byte(sample(Normal).mouse(ntconsole.MousePress, 6, 3, 1000).mouse(ntconsole.MouseDrag, 9, 5, 0).hide().ask("Sure?", "", false).
		wait(500).keys("y", "esc", "ctrl+t").wait(500).keys("y").hide().keys("y").wait(500).keys("y")))
	// A search that browsing has hidden, under a question that goes.
	f.Add([]byte(session{}.size(20, 6).run("/use a").keys("ctrl+r", "a").ask("Delete?", "", true).hide().gone().keys("alt+up", "x").hide()))
	// Gone by its Live, with no frame before the key.
	f.Add([]byte(session{}.size(30, 8).ask("One?", "", true).wait(500).hide().gone().keys("y")))
	// Characters that count no cells by graphemes, alone or with others.
	for _, s := range [][2]string{
		{"\u0600D\u0600e\u0600l", "\u0600\u0661 \u0600\u0662 files"},
		{"\u200d\u093e", "\ufe0f\u093e \u0301\u093e"},
		{"\ufffd\u093e", "\U0001171e"},
		{"👨\u200d👩\u200d👧", "क्षक्ष"},
	} {
		f.Add([]byte(session{}.size(30, 12).ask(s[0], s[1], false).wait(500).keys("y")))
	}
	// Asked in one column, where nothing counts as shown, and then widened.
	f.Add([]byte(session{}.size(1, 12).ask("Delete?", "", false).wait(500).keys("esc", "y").size(20, 6).keys("y").wait(500).keys("y")))
	for _, s := range hostile {
		f.Add([]byte(session{}.size(9, 5).ask(s, s, false).wait(500).keys("y", "ctrl+end", "y")))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		d := &feed{data}
		var bs []*Block
		now := time.Unix(0, 0)
		clock := func() time.Time { return now }
		c := fuzzConsole(&bs, clock)
		book := askBook(t, c, clock)
		none := newFeed(0, func() {}).Add(Info{Title: "elsewhere"})
		block := func() *Block {
			if len(bs) == 0 {
				return none
			}
			return bs[d.next()%len(bs)]
		}
		w, h := 0, 0
		var frame *ntconsole.Frame
		writers := [2]io.Writer{c.Log.Writer(ntconsole.KindOutput), c.Log.Writer(ntconsole.KindError)}
		hidden, drew := false, true
		press := func(k ntconsole.Key) {
			book.Press(c.pressed(k), func() { c.Update(k) })
		}
		s := checkConsole(t, c, book, w, h, frame, len(bs) == 0)
		for range 200 {
			if len(d.b) == 0 {
				break
			}
			was, back := c.frames[c.frame], !s.Following && !c.mark.on
			op := d.next() % 17
			switch op {
			case 0, 1:
				press(d.key())
			case 2:
				now = now.Add(time.Duration(d.next()) * 4 * time.Millisecond)
				c.Mouse(ntconsole.Mouse{Action: ntconsole.MouseAction(d.next() % 5), X: d.next()%(w+4) - 2, Y: d.next()%(h+4) - 2, Time: now}, s, w, h, frame)
			case 3:
				c.Log.Add(ntconsole.Kind(d.next()%5), d.text())
			case 4:
				_, _ = io.WriteString(writers[d.next()%2], d.text())
			case 5:
				w, h, frame = d.next()%60, d.next()%24, nil
				if b := d.next(); b%2 == 1 {
					frame = &ntconsole.Frame{Title: "console", Dim: b%4 == 3}
				}
				c.SetSize(w, h, frame)
				book.Size(c.sized())
			case 6:
				c.Run(d.text())
			case 7:
				c.TakeCopy()
				c.DragPastEdge()
			case 8:
				bs = append(bs, c.Feed.Add(d.info()))
			case 9:
				_, _ = io.WriteString(block(), d.text())
			case 10:
				block().Append(d.lines()...)
			case 11:
				block().Replace(d.lines()...)
			case 12:
				b, i := block(), d.info()
				b.Update(func(old *Info) { *old = i })
			case 13:
				c.SetOpen(block(), d.next()%2 == 1)
			case 14:
				c.SetDetail(Detail(d.next() % 4))
			case 15:
				if d.next()%2 == 0 {
					c.Clear()
				} else {
					c.Browse()
				}
			case 16:
				switch d.next() % 6 {
				case 0:
					text, body, flags := d.text(), d.text(), d.next()
					book.Ask(text, body, flags&1 != 0, flags&2 != 0)
				case 1:
					book.Gone()
				case 2:
					now = now.Add(time.Duration(d.next()) * 4 * time.Millisecond)
				case 3:
					k := d.key()
					k.Repeat = true
					press(k)
				case 4:
					hidden = !hidden
				case 5: // a line of text, a key at a time
					pace := time.Duration(d.next()) * time.Millisecond
					for _, r := range d.text() {
						now = now.Add(pace)
						press(ntconsole.Key{Code: r, Text: string(r)})
						if !hidden {
							s = checkConsole(t, c, book, w, h, frame, len(bs) == 0)
						}
					}
				}
			}
			if hidden {
				drew = false
				continue
			}
			s = checkConsole(t, c, book, w, h, frame, len(bs) == 0)
			// was is the frame before the operation, unless some were not drawn.
			if drew && back && !s.Following && slices.Contains([]int{3, 4, 8, 9, 10}, op) {
				checkStill(t, c, was)
			}
			drew = true
		}
		for _, b := range c.Feed.blocks { // roles do not change what a line says
			if want := cells.Sanitize(string(b.part)); b.begun && b.at(len(b.text)-1).line.Text() != want {
				t.Fatalf("an unfinished line is %q, want %q", b.at(len(b.text)-1).line.Text(), want)
			}
		}
	})
}
