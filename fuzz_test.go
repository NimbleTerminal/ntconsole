// Copyright (c) 2026 Neomantra Corp.

package ntconsole

import (
	"fmt"
	"io"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/charmbracelet/x/ansi"

	"nimbleterminal.dev/ntconsole/internal/askcheck"
)

// The fuzz targets check what the documentation promises, on any input. go
// test runs their seeds; see "Fuzzing" in AGENTS.md for the rest.

// hostile are seeds for text from outside: control sequences, wide, combining
// and zero-width characters, and bytes that are not UTF-8.
var hostile = []string{
	"", " ", "hello, world", "a\tb\r\nc\n\nd\n", "\x1b[31mred\x1b[m\x1b]0;title\a", "\u009b31mred",
	"\x9b31m\x80", "日本語 テキスト", "e\u0301\u0301 \u200d \ufe0f", "👩‍👩‍👧‍👦🇺🇸☺\ufe0f", "\xff\xfe\xc3", "a\xc3 b\xe6\x11", "\u2028\u202e\u200b", "\xba\ufe0f\ufe0f",
}

// noControls fails if text would send a terminal a control character.
func noControls(t *testing.T, what, text string) {
	t.Helper()
	if i := strings.IndexFunc(text, unicode.IsControl); i >= 0 {
		t.Fatalf("%s has a control character at %d: %q", what, i, text)
	}
}

// checkRows fails unless rows are h rows of at most w cells, with nothing in
// them that moves a terminal's cursor.
func checkRows(t *testing.T, rows []Line, w, h int) {
	t.Helper()
	if len(rows) != max(0, h) {
		t.Fatalf("%d rows, want %d", len(rows), h)
	}
	for y, l := range rows {
		noControls(t, fmt.Sprintf("row %d", y), l.Text())
		width := 0
		for _, sp := range l { // a style change between spans keeps them apart
			width += ansi.StringWidth(sp.Text)
		}
		if width > max(0, w) {
			t.Fatalf("row %d is %d cells wide, want at most %d: %q", y, width, w, l)
		}
	}
}

func FuzzSplit(f *testing.F) {
	for _, s := range append(hostile, "a b", `say "it's" 'a "b"' c\ d`, `"open`, `trailing\`, `"" ''`) {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, line string) {
		args, err := Split(line)
		if err != nil {
			return
		}
		quoted := make([]string, len(args))
		for i, a := range args {
			quoted[i] = `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(a) + `"`
		}
		again, err := Split(strings.Join(quoted, " "))
		if err != nil || !slices.Equal(again, args) {
			t.Fatalf("%q splits into %q, which quoted splits into %q, %v", line, args, again, err)
		}
	})
}

// A completion can always be put in place of the word it completes, and is
// then one argument.
func FuzzComplete(f *testing.F) {
	for _, s := range hostile {
		f.Add("open "+s, 5+len(s), s, false)
		f.Add("open x "+s, 7, s+"x", true)
	}
	f.Add(`open "New F`, 11, "New Folder", false)
	f.Add(`open it\'s a`, 12, `a "b"`, false)
	f.Add("  OP", 4, "", false)
	f.Fuzz(func(t *testing.T, line string, cursor int, text string, raw bool) {
		r := NewRegistry()
		err := r.Register(Command{
			Name: "open", RawArgs: raw,
			Complete: func([]string, string) []Candidate { return []Candidate{{Text: text}, {Text: text + "x"}} },
			Run:      func(*Ctx, Invocation) error { return nil },
		})
		if err != nil {
			t.Fatal(err)
		}
		start, cands := r.Complete(line, cursor)
		cursor = max(0, min(cursor, len(line)))
		if start < 0 || start > cursor {
			t.Fatalf("start %d is not in 0..%d", start, cursor)
		}
		if utf8.ValidString(line) && !utf8.ValidString(line[:start]) {
			t.Fatalf("start %d is inside a character of %q", start, line)
		}
		if raw {
			return
		}
		word, before := cutCommand(line[:start])
		if len(cands) == 0 || !strings.EqualFold(word, "open") {
			return
		}
		had, err := Split(before)
		if err != nil {
			t.Fatalf("%q before the word does not split: %v", before, err)
		}
		for _, c := range cands {
			if c.Text == "" {
				continue
			}
			got, err := Split(before + c.Text)
			if err != nil || len(got) != len(had)+1 {
				t.Fatalf("%q completed with %q is %q, %v; want %d arguments", line[:start], c.Text, got, err, len(had)+1)
			}
		}
	})
}

// feed turns fuzz bytes into choices.
type feed struct{ b []byte }

func (d *feed) next() int {
	if len(d.b) == 0 {
		return 0
	}
	c := d.b[0]
	d.b = d.b[1:]
	return int(c)
}

func (d *feed) text() string {
	n := min(d.next()%24, len(d.b))
	s := string(d.b[:n])
	d.b = d.b[n:]
	return s
}

// key is a named key, a ctrl or alt chord, typed text or a paste.
func (d *feed) key() Key {
	switch d.next() % 6 {
	case 0, 1:
		return Key{Code: KeyEnter - rune(d.next()%13), Mod: [...]Mod{0, 0, 0, ModShift, ModCtrl}[d.next()%5]}
	case 2:
		return Key{Code: rune('a' + d.next()%26), Mod: ModCtrl}
	case 3:
		return Key{Code: rune("bfdy"[d.next()%4]), Mod: ModAlt}
	case 4:
		s := d.text()
		if s == "" {
			return Key{} // one without a name, such as shift by itself
		}
		r, _ := utf8.DecodeRuneInString(s)
		return Key{Code: r, Text: s}
	}
	return Key{Paste: true, Text: d.text()}
}

// keys writes the bytes that feed.key reads, for seeds.
type keys []byte

func (b keys) code(code rune) keys { return append(b, 0, byte(KeyEnter-code), 0) }
func (b keys) ctrl(r rune) keys    { return append(b, 2, byte(r-'a')) }
func (b keys) alt(r rune) keys     { return append(b, 3, byte(strings.IndexRune("bfdy", r))) }
func (b keys) typed(s string) keys { return b.text(4, s) }
func (b keys) paste(s string) keys { return b.text(5, s) }

func (b keys) text(kind byte, s string) keys {
	return append(append(b, kind, byte(len(s))), s...)
}

func FuzzEditor(f *testing.F) {
	var many keys // more kills than are kept, then a walk through them
	for range killRingSize + 2 {
		many = many.typed("ab").ctrl('u')
	}
	f.Add(uint8(0), []byte(many.ctrl('y').alt('y').alt('y')))
	f.Add(uint8(0), []byte(keys{}.typed("hello").typed(" world!").ctrl('w').ctrl('w').ctrl('y').alt('b').alt('d').alt('f')))
	f.Add(uint8(5), []byte(keys{}.paste("a b\r\nc d e f g h").code(KeyLeft).code(KeyBackspace).ctrl('k').ctrl('y')))
	for _, s := range hostile {
		f.Add(uint8(9), []byte(keys{}.typed(s).code(KeyLeft).code(KeyBackspace).ctrl('u').ctrl('y').paste(s)))
	}
	f.Fuzz(func(t *testing.T, limit uint8, data []byte) {
		e := NewEditor()
		e.Prompt, e.CharLimit = "> ", int(limit)
		for d := (&feed{data}); len(d.b) > 0; {
			k := d.key()
			before := e.Value()
			ev := e.Update(k)
			if ev.Kind == EventDeclined && e.Value() != before {
				t.Fatalf("declined %v, but %q became %q", k, before, e.Value())
			}
			if n := len(e.text); e.Cursor() < 0 || e.Cursor() > n || limit > 0 && n > int(limit) {
				t.Fatalf("after %v: cursor %d, %d graphemes, limit %d", k, e.Cursor(), n, limit)
			}
			if strings.ContainsAny(e.Value(), "\r\n") {
				t.Fatalf("after %v: a line break in %q", k, e.Value())
			}
			line, at := e.Line()
			if text := line.Text(); at < len(e.Prompt) || at > len(text) || text != e.Prompt+e.Value() {
				t.Fatalf("after %v: line %q, cursor at %d", k, text, at)
			}
			if len(e.ring) > killRingSize {
				t.Fatalf("%d kills kept", len(e.ring))
			}
		}
		// What is killed can be put back.
		e.Update(Key{Code: KeyLeft}) // ends a run of kills
		was := e.Value()
		if e.Update(Key{Code: 'k', Mod: ModCtrl}); e.Value() != was {
			if e.Update(Key{Code: 'y', Mod: ModCtrl}); e.Value() != was {
				t.Fatalf("%q killed and yanked is %q", was, e.Value())
			}
		}
	})
}

// The log keeps no control characters, and a writer given text in pieces
// logs the same lines as Add given all of it.
func FuzzLog(f *testing.F) {
	for _, s := range hostile {
		f.Add(s, s, uint8(3))
	}
	f.Add("⇢ ", "\x1b[3", uint8(1))
	f.Add("\xc2", "a\xc2\x01\x9bb\n\xe2\x80\x00\xae", uint8(0)) // whole once the control character is gone
	f.Fuzz(func(t *testing.T, mark, text string, piece uint8) {
		added, written := NewLog(0), NewLog(0)
		added.Add(KindOutput, text)
		w := written.Writer(KindOutput).(*logWriter)
		for s := text; s != ""; {
			n := min(len(s), int(piece)+1)
			_, _ = io.WriteString(w, s[:n])
			s = s[n:]
			lines, _ := written.Lines()
			for _, l := range lines {
				noControls(t, "an unfinished line", l.Text())
			}
		}
		w.flush()
		texts := func(l *Log) (out []string) {
			for _, e := range l.Entries() {
				noControls(t, "an entry", e.Text)
				out = append(out, e.Text)
			}
			return out
		}
		a, b := texts(added), texts(written)
		if text != "" && len(added.Entries()) < defaultLogMax && !slices.Equal(a, b) {
			t.Fatalf("%q added is %q, written %q", text, a, b)
		}
		marked := NewLog(0)
		marked.AddMarked(KindRemote, mark, text)
		texts(marked)
	})
}

// A host may draw a Screen it made itself, of any text, at any size.
func FuzzLayout(f *testing.F) {
	for i, s := range hostile {
		f.Add(s, s, s, s, i, uint8(i*7), uint8(i*2), uint8(i))
	}
	// A question taller than the room, scrolled from above its start.
	f.Add("Delete the level?\n\na.txt\nb.txt", "y yes", "", "", -1, uint8(12), uint8(5), uint8(16|4))
	f.Fuzz(func(t *testing.T, log, prompt, label, title string, cursor int, w, h, flags uint8) {
		s := Screen{
			Following: flags&1 != 0,
			Prompt:    Line{{Text: "> ", Role: RolePrompt}, {Text: prompt}},
			Cursor:    cursor,
		}
		for _, l := range strings.SplitN(log, "\n", 20) {
			s.Log = append(s.Log, Line{{Text: l}, {Text: label, Role: RoleSelection}})
		}
		for i := range int(flags>>1) % 20 {
			s.List = append(s.List, Line{{Text: label, Role: Role(i % numRoles)}, {Text: "  "}, {Text: title, Role: RoleMuted}})
		}
		if flags&2 != 0 {
			s.ListTitle = Line{{Text: title, Role: RoleAccent}}
		}
		if flags&16 != 0 {
			for _, l := range strings.SplitN(log, "\n", 20) {
				s.Question = append(s.Question, Line{{Text: l, Role: RoleAccent}})
			}
			s.questionTop = cursor
		}
		var frame *Frame
		if flags&4 != 0 {
			frame = &Frame{Title: title, Dim: flags&8 != 0}
		}
		checkRows(t, LayoutFramed(s, int(w), int(h), frame), int(w), int(h))
		out := RenderTermFramed(s, int(w), int(h), DefaultTermTheme(), frame)
		if got := strings.Count(out, "\n") + 1; h > 0 && got != int(h) {
			t.Fatalf("drawn as %d lines, want %d", got, h)
		}
	})
}

// fuzzModel is a console with commands that complete, print and fail.
func fuzzModel(slash bool, now func() time.Time) *Model {
	m, _ := New(Options{Prompt: "> ", Slash: slash, LogMax: 12, HistoryMax: 5, Now: now})
	m.OnText = func(ctx *Ctx, text string) { fmt.Fprint(ctx.Out, text) }
	for _, c := range []Command{
		{
			Name: "open", Aliases: []string{"o"}, Usage: "open NAME", Summary: "opens a file",
			Complete: func(args []string, _ string) []Candidate {
				return []Candidate{{Text: "New Folder"}, {Text: "news", Note: "today's"}, {Text: `a "b"`}, {Text: "日本", Example: true}}[:4-len(args)%5]
			},
			Run: func(ctx *Ctx, inv Invocation) error {
				fmt.Fprintln(ctx.Out, strings.Join(inv.Args, "\n"))
				ctx.Copy(inv.ArgLine)
				return nil
			},
		},
		{Name: "say", RawArgs: true, Run: func(ctx *Ctx, inv Invocation) error { return fmt.Errorf("said %s", inv.ArgLine) }},
	} {
		if err := m.Registry.Register(c); err != nil {
			panic(err)
		}
	}
	return m
}

// askBook, pressed and checkQuestion are in both fuzz tests, as they are all
// that needs ntconsole's types: internal/askcheck, which has the rest, cannot
// import it, being imported by the core's own tests.

// askBook keeps the books of the questions that m is asked.
func askBook(t *testing.T, m *Model, now func() time.Time) *askcheck.Book {
	return askcheck.New(t, now, func(text, body string, live func() bool, done func(string) error) {
		m.Ask(Question{Text: text, Body: body, Live: live, Done: done})
	})
}

// pressed is what the books need to know of k.
func pressed(k Key, selected func() bool) askcheck.Key {
	_, scrolls := scrollKey(k, 1)
	a := askcheck.Key{Paste: k.Paste, Repeat: k.Repeat, Scrolls: scrolls}
	a.Esc = !k.Paste && k.Mod == 0 && k.Code == KeyEsc
	a.CtrlC = !k.Paste && !k.Repeat && k.Mod == ModCtrl && k.Code == 'c'
	a.Elsewhere = (a.Esc || a.CtrlC) && selected() || k == Key{Repeat: k.Repeat}
	return a
}

// checkQuestion tells the books what a frame of s, w×h cells inside, shows of
// its question.
func checkQuestion(b *askcheck.Book, s Screen, w, h int) {
	var lines []string
	for _, l := range s.Question {
		lines = append(lines, l.Text())
	}
	b.Frame(lines, w, h, func(w, h, log int) (rows []string, marks []bool) {
		mark := Line{{Text: "x", Role: RoleSelection}}
		drawn := s
		if log > 0 {
			drawn = Screen{Question: s.Question, Following: true, Log: slices.Repeat([]Line{mark}, log)}
		}
		for _, l := range Layout(drawn, w, h) {
			rows = append(rows, l.Text())
			marks = append(marks, len(l) == 1 && l[0].Role == mark[0].Role)
		}
		return rows, marks
	})
}

// checkModel draws m as a host would and checks what is drawn.
func checkModel(t *testing.T, m *Model, book *askcheck.Book, w, h int, frame *Frame, sized bool) Screen {
	t.Helper()
	s := m.Screen()
	if s.Cursor < 0 || s.Cursor > len(s.Prompt.Text()) {
		t.Fatalf("cursor %d in %q", s.Cursor, s.Prompt.Text())
	}
	rows := LayoutFramed(s, w, h, frame)
	checkRows(t, rows, w, h)
	if w > 0 && h > 0 && (frame == nil || !frame.Dim) {
		cursors := 0
		for _, l := range rows {
			for _, sp := range l {
				if sp.Role == RoleCursor {
					cursors++
				}
			}
		}
		if cursors != 1 {
			t.Fatalf("%d cursors drawn in %d×%d", cursors, w, h)
		}
	}
	iw, ih := frame.Inner(w, h)
	if sized {
		checkQuestion(book, s, iw, ih)
	} else {
		checkQuestion(book, s, 0, 0)
	}
	if sized && !s.Following && iw > 0 {
		title, list := listRegion(s, iw, ih-1)
		room := ih - 2 - len(list) // less the prompt and the marker
		if title != nil {
			room--
		}
		shown := 0
		for _, r := range func() []logRow { _, r := layoutRows(s, iw, ih); return r }() {
			if r.line >= 0 {
				shown++
			}
		}
		if room > 0 && shown != room {
			t.Fatalf("scrolled back in %d×%d, %d log rows are shown and %d fit", iw, ih, shown, room)
		}
	}
	if text, ok := m.Selection(); ok {
		all := m.Log.order()
		for _, l := range strings.Split(text, "\n") {
			if !slices.ContainsFunc(all, func(ln logLine) bool { return strings.Contains(ln.text, l) }) {
				t.Fatalf("selected %q, which no line has", l)
			}
		}
	}
	return s
}

// session writes the bytes that FuzzModel reads, for seeds. Its first byte
// says whether commands start with a slash.
type session []byte

func (b session) key(ks keys) session            { return append(append(b, 0), ks...) }
func (b session) log(k Kind, s string) session   { return append(b, keys{3, byte(k)}.lenText(s)...) }
func (b session) write(w byte, s string) session { return append(b, keys{4, w}.lenText(s)...) }
func (b session) run(line string) session        { return append(b, keys{6}.lenText(line)...) }
func (b session) copied() session                { return append(b, 7) }
func (b session) gone() session                  { return append(b, 8, 1) }
func (b session) wait(ms int) session            { return append(b, 8, 2, byte(ms/4)) }
func (b session) held(ks keys) session           { return append(append(b, 8, 3), ks...) }
func (b session) hide() session                  { return append(b, 8, 4) } // or shows again
func (b session) line(pace int, s string) session {
	return append(b, keys{8, 5, byte(pace)}.lenText(s)...) // a key each pace ms
}

// ask asks a question, with a Live if live, and one whose Done asks it again if
// again. A text or body of more than 23 bytes is cut.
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
	b = append(b, 8, 0)
	for _, s := range []string{text, body} {
		b = append(b, keys{}.lenText(s[:min(len(s), 23)])...)
	}
	return append(b, flags)
}

func (b session) size(w, h int, framed bool) session {
	f := byte(0)
	if framed {
		f = 1
	}
	return append(b, 5, byte(w), byte(h), f)
}

// mouse is an event ms after the last one.
func (b session) mouse(a MouseAction, x, y, ms int) session {
	return append(b, 2, byte(ms/4), byte(a), byte(x+2), byte(y+2))
}

func (b keys) lenText(s string) []byte { return append(append(b, byte(len(s))), s...) }

// FuzzModel plays a session: keys, pastes, mouse, output, resizes, and
// questions, which nobody may answer unseen or by accident.
func FuzzModel(f *testing.F) {
	enter, tab := keys{}.code(KeyEnter), keys{}.code(KeyTab)
	// The menu, a completed argument, history and its search.
	f.Add([]byte(session{1}.key(keys{}.typed("/")).key(keys{}.code(KeyDown)).key(tab).key(keys{}.typed("ne")).key(tab).key(enter).
		key(keys{}.typed("/say hi")).key(enter).key(keys{}.code(KeyUp)).key(keys{}.code(KeyUp)).key(keys{}.code(KeyDown)).
		key(keys{}.ctrl('r')).key(keys{}.typed("ne")).key(keys{}.ctrl('r')).key(enter)))
	f.Add([]byte(session{0}.key(keys{}.typed("o n")).key(tab).key(keys{}.code(KeyEsc)).key(enter).run("open a 'b c'").run("nope").run("help")))
	// Scrolled back while lines leave the log, and while the size changes.
	back := session{1}.size(20, 6, false)
	for i := range 12 {
		back = back.log(Kind(i%5), fmt.Sprintf("%d one two three four", i))
	}
	back = back.key(keys{}.code(KeyPgUp)).key(keys{}.code(KeyPgUp)).key(keys{}.code(KeyPgUp))
	leaving := slices.Clone(back)
	for i := range 6 {
		leaving = leaving.log(KindOutput, fmt.Sprint("more ", i))
	}
	f.Add([]byte(leaving.key(keys{}.code(KeyPgDown)).key(keys{}.code(KeyPgDown))))
	f.Add([]byte(slices.Clone(back).size(9, 6, false).size(40, 20, true).size(12, 5, true).mouse(MouseWheelDown, 3, 2, 0)))
	// A drag over several lines and past the edge, a word and a line, then
	// the lines go.
	sel := slices.Clone(back).mouse(MousePress, 3, 1, 1000).mouse(MouseDrag, 9, 3, 0).mouse(MouseDrag, 4, -1, 0).copied().
		mouse(MouseRelease, 4, 0, 0).copied()
	for range 3 {
		sel = sel.mouse(MousePress, 6, 2, 100).mouse(MouseRelease, 6, 2, 0)
	}
	f.Add([]byte(sel.key(keys{}.ctrl('l')).log(KindOutput, "x")))
	// A line that is selected before all of it is written, and is then
	// shorter: "\xc3" is drawn as U+FFFD until the rest of the é comes.
	f.Add([]byte(session{1}.size(20, 4, false).write(0, "ab\xc3").mouse(MousePress, 0, 2, 1000).mouse(MouseDrag, 9, 2, 0).
		write(0, "\xa9").write(1, "other\n").write(0, "\r").write(0, "\n")))
	for _, s := range hostile {
		f.Add([]byte(session{1}.size(12, 9, false).log(KindOutput, s).key(keys{}.paste(s)).write(1, s).size(5, 5, true).
			mouse(MousePress, 1, 1, 1000).mouse(MouseDrag, 3, 3, 0).run("open " + s)))
	}
	// A question of more rows than fit: answered too soon, then unread, then
	// read to its end and answered; and one dismissed with esc, unread.
	long := "a\nb\nc\nd\ne\nf\ng\nh"
	y, pgdown, end := keys{}.typed("y"), keys{}.code(KeyPgDown), keys{0, byte(KeyEnter - KeyEnd), 4} // ctrl+end
	esc := keys{}.code(KeyEsc)
	asked := slices.Clip(session{1}.size(20, 6, false).ask("Delete?", long, false)) // each seed gets its own copy
	f.Add([]byte(asked.key(y).wait(500).key(y).key(pgdown).wait(500).key(y).key(end).key(y)))
	f.Add([]byte(asked.key(y).wait(500).key(keys{}.code(KeyEnter)).held(y).key(keys{}.paste("y")).key(end).held(esc).key(y)))
	f.Add([]byte(asked.key(esc).wait(500).key(esc).askTwice("Again?", "").wait(500).key(keys{}.typed("n")).key(y).wait(500).key(y)))
	// A key 300 ms in starts the 400 ms again.
	f.Add([]byte(session{1}.size(30, 8, false).ask("Delete?", "", false).wait(300).key(keys{}.typed("x")).wait(300).key(y).wait(500).key(y)))
	// Lines of text, typed long after the question was first drawn.
	for _, line := range []string{"try again", "why is that", "only the lamp", "/play"} {
		f.Add([]byte(session{1}.size(30, 8, false).ask("Delete?", "", false).wait(1000).line(80, line).wait(500).key(y)))
	}
	// Other keys after the wait: a paste, one held, and one before its end shows.
	f.Add([]byte(asked.wait(500).key(keys{}.paste("y")).key(end).key(y).wait(500).held(y).key(y).wait(500).key(y)))
	f.Add([]byte(asked.wait(500).key(y).key(end).key(y).wait(500).key(y)))
	// The key that answered, held down, also as the next question shows.
	f.Add([]byte(session{1}.size(30, 8, false).ask("One?", "", false).wait(500).key(y).held(y).held(y).key(y).held(y)))
	f.Add([]byte(session{1}.size(30, 8, false).ask("One?", "", false).ask("Two?", "", false).wait(500).key(y).held(y).wait(300).held(y).wait(300).key(y).wait(500).key(y)))
	// Shift by itself, and a capital after it.
	f.Add([]byte(session{1}.size(30, 8, false).ask("Delete?", "", false).wait(500).key(keys{}.typed("")).key(keys{}.typed("Y"))))
	// Without a size for a while, as when the console is hidden.
	f.Add([]byte(session{1}.size(30, 8, false).ask("Delete?", "", false).wait(1000).hide().size(0, 0, false).wait(1000).size(30, 8, false).hide().
		wait(12).key(y).wait(500).key(y)))
	// Turned down, gone by its Live, and one waiting behind it.
	f.Add([]byte(session{1}.size(30, 8, true).ask("One?", "", true).ask("Two?", "", true).wait(500).key(keys{}.ctrl('c')).
		wait(500).gone().key(y).wait(500).key(y).ask("Three?", "", true).gone().key(y)))
	// Asked while the console is hidden, and before it has a size.
	f.Add([]byte(session{1}.ask("Delete?", "", false).wait(500).key(y).size(20, 6, false).hide().ask("Sure?", "", false).
		wait(500).key(y).wait(500).key(y).hide().key(y).wait(500).key(y).key(y)))
	// Gone by its Live, with no frame before the key.
	f.Add([]byte(session{1}.size(30, 8, false).ask("One?", "", true).wait(500).hide().gone().key(y)))
	// Asked in one column, where nothing counts as shown, and then widened.
	f.Add([]byte(session{1}.size(1, 12, false).ask("Delete?", "", false).wait(500).key(esc).key(y).size(20, 6, false).key(y).wait(500).key(y)))
	for _, s := range hostile {
		f.Add([]byte(session{1}.size(9, 5, false).ask(s, s, false).wait(500).key(y).key(end).key(y)))
	}
	// Characters that count no cells by graphemes, alone or with others.
	for _, s := range [][2]string{
		{"\u0600D\u0600e\u0600l", "\u0600\u0661 \u0600\u0662 files"},
		{"\u200d\u093e", "\ufe0f\u093e \u0301\u093e"},
		{"\ufffd\u093e", "\U0001171e"},
		{"👨\u200d👩\u200d👧", "क्षक्ष"},
	} {
		f.Add([]byte(session{1}.size(30, 12, false).ask(s[0], s[1], false).wait(500).key(y)))
	}
	// Characters that are wider by wcwidth than by graphemes.
	f.Add([]byte(session{1}.size(9, 12, false).ask("क्षक्ष", strings.Repeat("a\U0001F3FB", 4), false).wait(500).key(y)))
	f.Fuzz(func(t *testing.T, data []byte) {
		d := &feed{data}
		now := time.Unix(0, 0)
		clock := func() time.Time { return now }
		m := fuzzModel(d.next()%4 != 0, clock)
		book := askBook(t, m, clock)
		w, h, sized := 40, 12, false
		var frame *Frame
		writers := [2]io.Writer{m.Log.Writer(KindOutput), m.Log.Writer(KindError)}
		hidden := false
		press := func(k Key) {
			book.Press(pressed(k, m.HasSelection), func() { m.Update(k) })
		}
		resize := func() {
			m.SetSize(w, h, frame)
			iw, ih := frame.Inner(w, h)
			book.Size(iw > 0 && ih > 0)
		}
		s := checkModel(t, m, book, w, h, frame, sized)
		for range 200 {
			if len(d.b) == 0 {
				break
			}
			switch d.next() % 9 {
			case 0, 1:
				press(d.key())
			case 2: // the pointer, a little outside the console too
				now = now.Add(time.Duration(d.next()) * 4 * time.Millisecond)
				m.Mouse(Mouse{Action: MouseAction(d.next() % 5), X: d.next()%(w+4) - 2, Y: d.next()%(h+4) - 2, Time: now}, s, w, h, frame)
			case 3:
				m.Log.Add(Kind(d.next()%5), d.text())
			case 4:
				_, _ = io.WriteString(writers[d.next()%2], d.text())
			case 5:
				w, h, frame = d.next()%60, d.next()%24, nil
				if b := d.next(); b%2 == 1 {
					frame = &Frame{Title: "console", Dim: b%4 == 3}
				}
				sized = true
				resize()
			case 6:
				m.Run(d.text())
			case 7:
				m.TakeCopy()
				m.DragPastEdge()
			case 8:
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
						press(Key{Code: r, Text: string(r)})
						if !hidden {
							s = checkModel(t, m, book, w, h, frame, sized)
						}
					}
				}
			}
			if !hidden {
				s = checkModel(t, m, book, w, h, frame, sized)
			}
		}
	})
}
