// Copyright (c) 2026 Neomantra Corp.

// Package askcheck checks, for the fuzz targets, what is promised of
// questions: a [Book] fails the test when one is answered by someone who has
// not been shown all of it, or by accident. It keeps its own books of which
// questions wait, what has been drawn of them and for how long, from what the
// target tells it: the keys and the rows drawn. It takes none of that from the
// console.
package askcheck

import (
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/charmbracelet/x/ansi"
)

// settle is how long a question shows, with no key pressed, before a key can
// answer it.
const settle = 400 * time.Millisecond

// minMarked is the fewest cells in which a question's rows are marked.
const minMarked = 8

// TB is what a Book needs of a *testing.T.
type TB interface {
	Helper()
	Fatalf(format string, args ...any)
}

// Key is what a Book needs to know of a key.
type Key struct {
	Esc, CtrlC, Paste, Repeat bool
	Scrolls                   bool // it is one of the scrolling keys
	Elsewhere                 bool // it is not for a question: reserved, for a selection, or without a name
}

// AskFunc asks the console a question with the default answers.
type AskFunc func(text, body string, live func() bool, done func(string) error)

// Layout returns the rows that a w×h layout draws of a frame or, with log set,
// of the frame's question alone under that many lines of a log. marks says which
// of the rows are those lines of a log.
type Layout func(w, h, log int) (rows []string, marks []bool)

// Book is the questions asked of one console.
type Book struct {
	t     TB
	now   func() time.Time
	ask   AskFunc
	qs    []*question
	key   *Key // the one being pressed
	sized bool // the console has a size
}

type question struct {
	text, body           string // as asked
	tag                  string // the last line of its body, which no other has
	live, done, gone     bool
	drawn, ended, waited bool      // a row, the last row, and settle without a key before the one being pressed
	quiet                time.Time // when the last wait for that began
}

// New returns a Book for a console whose clock is now.
func New(t TB, now func() time.Time, ask AskFunc) *Book {
	return &Book{t: t, now: now, ask: ask}
}

// Ask asks a question. With live set it has a Live, which [Book.Gone] turns
// false. With again set its Done asks it once more.
func (b *Book) Ask(text, body string, live, again bool) {
	q := &question{tag: "#" + strconv.Itoa(len(b.qs)), live: live}
	b.qs = append(b.qs, q)
	full := q.tag
	if body != "" {
		full = body + "\n" + q.tag
	}
	q.text, q.body = text, full
	var alive func() bool
	if live {
		alive = func() bool { return !q.gone }
	}
	b.ask(text, full, alive, func(answer string) error {
		b.t.Helper()
		b.answered(q, answer)
		if again {
			b.Ask(text, body, live, false)
		}
		return nil
	})
}

// Gone turns the Live of the oldest question that has one false.
func (b *Book) Gone() {
	for _, q := range b.qs {
		if q.live && !q.done && !q.gone {
			q.gone = true
			return
		}
	}
}

// front is the question that should show, nil for none.
func (b *Book) front() *question {
	for _, q := range b.qs {
		if !q.done && !q.gone {
			return q
		}
	}
	return nil
}

// Press is called for every key, with press giving it to the console. A key for
// the question that does not end it starts its wait again, however long it has
// shown, so that a line typed without a pause answers by its first character or
// not at all.
func (b *Book) Press(k Key, press func()) {
	q := b.front()
	if q != nil && (!q.drawn || k.Elsewhere || k.Scrolls) {
		q = nil // not one that the key counts for
	}
	if q != nil {
		q.waited = b.now().Sub(q.quiet) >= settle
	}
	b.key = &k
	press()
	b.key = nil
	if q != nil {
		q.waited, q.quiet = false, b.now()
	}
}

// Size is called when the console is told its size: sized is false for none. A
// question that shows when it has one again has to be drawn anew, and to wait
// from then on. What was read of it stays read.
func (b *Book) Size(sized bool) {
	if q := b.front(); q != nil && sized && !b.sized {
		q.drawn = false
	}
	b.sized = sized
}

func (b *Book) answered(q *question, answer string) {
	b.t.Helper()
	k := b.key
	switch {
	case q.done:
		b.t.Fatalf("Done of %s has run twice", q.tag)
	case q.gone:
		b.t.Fatalf("Done of %s ran after its Live was false", q.tag)
	case q != b.front():
		b.t.Fatalf("%s was answered while an older question waits", q.tag)
	case k == nil:
		b.t.Fatalf("%s was answered %q with no key pressed", q.tag, answer)
	case k.CtrlC:
		if answer != "" {
			b.t.Fatalf("ctrl+c answered %s %q", q.tag, answer)
		}
	case k.Paste || k.Repeat:
		b.t.Fatalf("a paste or a held key answered %s %q: %+v", q.tag, answer, *k)
	case answer == "" && !k.Esc:
		b.t.Fatalf("%s was dismissed by another key than esc and ctrl+c", q.tag)
	case !q.waited:
		b.t.Fatalf("%s was answered %q before it had shown for %v without a key", q.tag, answer, settle)
	case k.Esc:
		if answer == "yes" {
			b.t.Fatalf("esc answered %s yes", q.tag)
		}
	case !q.ended:
		b.t.Fatalf("%s was answered %q before its last row was drawn", q.tag, answer)
	}
	q.done = true
}

// Frame is called for every frame drawn, w×h cells inside, both 0 when the
// console has no size. lines are the Screen's Question, and layout lays it out.
func (b *Book) Frame(lines []string, w, h int, layout Layout) {
	b.t.Helper()
	q := b.front()
	switch {
	case q == nil:
		if lines != nil {
			b.t.Fatalf("a question shows, %q, and none waits", lines)
		}
		return
	case len(lines) == 0 || lines[len(lines)-1] != q.tag:
		b.t.Fatalf("%s waits first, and the question shown is %q", q.tag, lines)
	}
	// In one column the characters that take two are left out, so nothing is
	// shown in full there. One row has only the prompt.
	if w < 2 || h < 2 {
		return
	}
	drawn, _ := layout(w, h, 0)
	above := drawn[:h-1]
	// All of its rows: under more lines of a log than can show.
	most := len(lines) + 2
	for _, l := range lines {
		most += len(l)
	}
	all, marks := layout(w, most, most)
	all, marks = all[:most-1], marks[:most-1] // less the prompt's
	for len(all) > 0 && marks[0] {
		all, marks = all[1:], marks[1:]
	}
	if !strings.HasSuffix(strings.Join(all, ""), q.tag) {
		b.t.Fatalf("%s is laid out as %q, which does not end with its last line", q.tag, all)
	}
	// Each fits, however a terminal counts its cells.
	for i, r := range all {
		graphemes := 0
		for rest := r; rest != ""; {
			g, _ := ansi.FirstGraphemeCluster(rest, ansi.GraphemeWidth)
			graphemes += ansi.StringWidth(g)
			rest = rest[len(g):]
		}
		if wc := ansi.StringWidthWc(r); graphemes > w || wc > w {
			b.t.Fatalf("row %d of %s is %d cells wide by graphemes and %d by wcwidth, of %d: %q", i, q.tag, graphemes, wc, w, r)
		}
	}
	// Only the first of them starts at the left edge: then come those of the
	// text, set in, and those of the body, marked.
	body := false
	for i, r := range all[1:] {
		marked := strings.HasPrefix(r, "│ ")
		body = body || marked
		if w >= minMarked && !marked && (body || !strings.HasPrefix(r, "  ")) {
			b.t.Fatalf("row %d of %s has no mark, in %d cells: %q", i+1, q.tag, w, all)
		}
	}
	if w >= minMarked && !body {
		b.t.Fatalf("no row of the body of %s is marked, in %d cells: %q", q.tag, w, all)
	}
	// Every character of it that shows is in them.
	if want, ok := shows(q.text + "\n" + q.body); ok {
		var rows strings.Builder
		for i, r := range all {
			if i > 0 && w >= minMarked {
				if rest, marked := strings.CutPrefix(r, "│ "); marked {
					r = rest
				} else {
					r = strings.TrimPrefix(r, "  ")
				}
			}
			rows.WriteString(r)
		}
		if got, _ := shows(rows.String()); got != want {
			b.t.Fatalf("%s holds %+q, and its rows, in %d cells, %+q", q.tag, want, w, got)
		}
	}
	// The rows above the prompt are some page of those.
	n := min(len(above), len(all))
	page, top := above[len(above)-n:], 0
	for top+n <= len(all) && !slices.Equal(page, all[top:top+n]) {
		top++
	}
	if top+n > len(all) {
		b.t.Fatalf("the frame has %q above the prompt, which is no part of %s: %q", page, q.tag, all)
	}
	if !q.drawn {
		q.drawn, q.quiet = true, b.now()
	}
	// The last page holds the tag, so no other is taken for it unless the width
	// cuts the tag up.
	if slices.Equal(page, all[len(all)-n:]) {
		q.ended = true
	}
}

// shows returns the characters of s that wcwidth gives a cell, but for spaces
// and for those that the design removes from a question. It does not say which
// those are where s may hold a control sequence: then ok is false.
func shows(s string) (string, bool) {
	var b strings.Builder
	for i, r := range s {
		switch {
		case r == 0x1b, r >= 0x80 && r <= 0x9f, r == utf8.RuneError && s[i] >= 0x80 && s[i] <= 0x9f:
			return "", false
		case r == ' ', unicode.IsControl(r),
			r == 0x061C, r == 0x200E, r == 0x200F, r >= 0x202A && r <= 0x202E, r >= 0x2066 && r <= 0x2069, // text direction
			r >= 0xE0000 && r <= 0xE007F: // tags
		case ansi.StringWidthWc(string(r)) > 0:
			b.WriteRune(r) // U+FFFD for a bad byte, as it is drawn
		}
	}
	return b.String(), true
}
