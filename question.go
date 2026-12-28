// Copyright (c) 2026 Neomantra Corp.

package ntconsole

import (
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/charmbracelet/x/ansi"

	"nimbleterminal.dev/ntconsole/internal/cells"
)

// askSettle is how long a question shows, with no key pressed, before a key
// can answer it.
const askSettle = 400 * time.Millisecond

// Question is something to ask, answered with one key.
//
// Of the rows a question takes, only the first of Text starts at the left edge:
// a row Text wraps onto starts with two spaces, and every row of Body with "│ ",
// so that no words in either can pass for a question of their own. A console with
// fewer than 8 cells across, inside a frame if it has one, has no room for these
// marks.
//
// What is shown is plain text. A control sequence that is ended is removed with
// all that is in it. One that is not ended on its line loses only its start, so
// it hides nothing that follows, and of one that begins with a control character
// from U+0080 to U+009F written as UTF-8, only that character goes. Other control
// characters, text-direction characters and the invisible tag characters
// (U+E0000 to U+E007F) are removed too, and other characters without a width,
// such as U+200B, are not shown. Some join with what follows them into one that
// counts no cells, as U+0600 does: of those, the characters that have a width by
// wcwidth are shown. None of that leaves a sign, so a program that
// asks about text from elsewhere, and must show all of it, escapes it first, as
// fmt's %+q does. %q is not enough: it leaves variation selectors and a few other
// invisible characters as they are.
type Question struct {
	// Text is what is asked, and what the log keeps. It wraps, and its line
	// breaks become spaces.
	Text string
	// Body is more to read before answering, under Text: the files that
	// would go, or all of a command. It keeps its line breaks. It is not
	// logged.
	Body string
	// Answers are the choices. ID is what Done is given, Keys choose it, and
	// Label is shown, or ID if it is empty. Nil means yes (y) and no (n or
	// esc), with the IDs "yes" and "no". An answer that is disabled or has no
	// keys is not offered.
	//
	// The answer that has esc is given before the question has been read to its
	// end. So give esc only to an answer that does nothing.
	Answers Actions
	// Done is called with the ID of the answer, or "" when the question was
	// dismissed. An error it returns is logged as a command's is. It runs in
	// [Model.Update] and may do what a command may, such as ask again.
	Done func(answer string) error
	// Live, if set, says whether the question still wants an answer. The
	// console calls it before drawing the question and before taking a key for
	// it. Once it returns false the question goes away, and Done is not called.
	// After a change that no key caused, call [Log.Wake] to have it looked at.
	//
	// Live must not call the Model, as Asking, Busy, Popup and Screen all call
	// Live.
	Live func() bool
}

// defaultAnswers are a question's when it has none of its own.
var defaultAnswers = Actions{
	{ID: "yes", Keys: []string{"y"}, Label: "yes"},
	{ID: "no", Keys: []string{"n", "esc"}, Label: "no"},
}

// asked is a question in the queue, cleaned, and how far it has got.
type asked struct {
	lines   []string // Text, then the lines of Body
	answers Actions  // those offered
	done    func(answer string) error
	live    func() bool

	kept   *wrapped  // its rows at the last width drawn, nil before
	top    int       // the first row shown, of one that does not fit
	drawn  bool      // a row of it has been
	ended  bool      // its last row has been
	since  time.Time // when askSettle last started, once drawn
	waited bool      // and it is over
}

func newAsked(q Question) *asked {
	a := &asked{lines: []string{questionLine(q.Text)}, done: q.Done, live: q.Live}
	if q.Body != "" {
		body := strings.ReplaceAll(strings.ReplaceAll(q.Body, "\r\n", "\n"), "\r", "\n")
		for _, l := range strings.Split(strings.TrimSuffix(body, "\n"), "\n") {
			a.lines = append(a.lines, questionLine(l))
		}
	}
	answers := q.Answers
	if answers == nil {
		answers = defaultAnswers
	}
	for _, c := range answers {
		if c.Disabled != "" || len(c.Keys) == 0 {
			continue
		}
		if c.Label == "" {
			c.Label = c.ID
		}
		c.Label = cleanLine(c.Label)
		a.answers = append(a.answers, c)
	}
	return a
}

// cleanLine is s as one line, without what could disguise it.
func cleanLine(s string) string { return cleanText(cells.OneLine(dropSequences(s))) }

// questionLine is a line of a question's Text or Body as it is shown: cleaned,
// and with no grapheme that counts no cells, since such a one is not drawn,
// whatever it holds. U+0600 and the letter after it are one. Of each, the
// characters that show are kept: see visible.
func questionLine(s string) string {
	s = cleanLine(s)
	if isASCII(s) {
		return s
	}
	var b strings.Builder
	b.Grow(len(s))
	for s != "" {
		g, w := cells.FirstGrapheme(s)
		s = s[len(g):]
		if w == 0 {
			g = visible(g)
		}
		b.WriteString(g)
	}
	return b.String()
}

func isASCII(s string) bool {
	for i := range len(s) {
		if s[i] >= utf8.RuneSelf {
			return false
		}
	}
	return true
}

// visible is the characters of s that wcwidth gives a cell.
func visible(s string) string {
	return strings.Map(func(r rune) rune {
		if ansi.StringWidthWc(string(r)) == 0 {
			return -1
		}
		return r
	}, s)
}

// dropSequences takes the control sequences out of s. Of one that is not ended
// it takes only the introducer: a terminal, and [cells.Sanitize], would hide all
// that follows.
func dropSequences(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for s != "" {
		if n := sequence(s); n > 0 {
			s = s[n:]
			continue
		}
		r, n := utf8.DecodeRuneInString(s)
		b.WriteRune(r) // U+FFFD for a bad byte, which must not join another
		s = s[n:]
	}
	return b.String()
}

// The C1 controls that begin or end a control sequence. ESC and the byte 0x40
// below one mean the same: ESC [ is c1CSI.
const (
	c1DCS = 0x90
	c1SOS = 0x98
	c1CSI = 0x9b
	c1ST  = 0x9c // the end of a DCS, SOS, OSC, PM or APC
	c1OSC = 0x9d
	c1PM  = 0x9e
	c1APC = 0x9f
)

const escape = 0x1b

// introduces reports whether c, which is not part of a longer character, begins
// a control sequence.
func introduces(c byte) bool {
	switch c {
	case escape, c1DCS, c1SOS, c1CSI, c1OSC, c1PM, c1APC:
		return true
	}
	return false
}

// sequence returns how many bytes to drop at the start of s, 0 if no control
// sequence begins there: all of one that is ended, or else its introducer. It
// looks no further than the next introducer or line break.
func sequence(s string) int {
	if !introduces(s[0]) {
		return 0
	}
	kind, intro := s[0], 1
	if kind == escape && len(s) > 1 && s[1] < 0x60 && introduces(s[1]+0x40) {
		kind, intro = s[1]+0x40, 2
	}
	at := intro
	span := func(lo, hi byte) { // passes any bytes from lo to hi
		for at < len(s) && s[at] >= lo && s[at] <= hi {
			at++
		}
	}
	final := byte('@')
	switch kind {
	case c1CSI:
		span('0', '?')
	case escape:
		final = '0'
	default:
		if n := stringEnd(s[intro:], kind); n > 0 {
			return intro + n
		}
		return intro
	}
	span(' ', '/')
	if at < len(s) && s[at] >= final && s[at] <= '~' {
		return at + 1
	}
	return intro
}

// stringEnd returns where the string of a sequence of this kind ends in s, past
// its terminator; 0 if it is not ended.
func stringEnd(s string, kind byte) int {
	for i := 0; i < len(s); {
		r, n := utf8.DecodeRuneInString(s[i:])
		switch {
		case s[i] == c1ST, r == c1ST, r == '\a' && kind == c1OSC:
			return i + n
		case strings.HasPrefix(s[i:], "\x1b\\"):
			return i + 2
		case introduces(s[i]), r == '\n', r == '\r', r == 0x18, r == 0x1a: // the last two cancel it
			return 0
		}
		i += n
	}
	return 0
}

// cleanText is one line of text, whose control sequences have been dropped,
// without what could disguise it.
func cleanText(s string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r == 0x061C, r == 0x200E, r == 0x200F, r >= 0x202A && r <= 0x202E, r >= 0x2066 && r <= 0x2069, // text direction
			r >= 0xE0000 && r <= 0xE007F: // tags
			return -1
		}
		return r
	}, cells.Sanitize(s))
}

// text is what is asked, without the body.
func (q *asked) text() string { return q.lines[0] }

// screenLines are the question's lines for a Screen, which the host may change.
func (q *asked) screenLines() []Line {
	spans := make([]Span, len(q.lines))
	lines := make([]Line, len(q.lines))
	for i, l := range q.lines {
		spans[i] = Span{Text: l, Role: RoleNormal}
		lines[i] = spans[i : i+1 : i+1]
	}
	spans[0].Role = RoleAccent
	return lines
}

// answer finds the answer that k gives. A capital letter counts as the small
// one, unless an answer has the capital as a key of its own.
func (q *asked) answer(k Key) (Action, bool) {
	if len(splitGraphemes(k.Text)) > 1 {
		return Action{}, false // text that arrived at once, even if it spells a key's name
	}
	typed := printable(k)
	if k.Text == "" && k.Mod&ModShift != 0 {
		typed = strings.ToUpper(typed)
	}
	for _, name := range []string{typed, k.String(), strings.ToLower(typed)} {
		if name == "" {
			continue
		}
		if a, ok := q.answers.Match(Key{Text: name}); ok {
			return a, true
		}
	}
	return Action{}, false
}

// Ask asks q, after any questions already waiting. The question shows above the
// prompt, with its answers in the prompt's place, and takes the keys until it is
// answered or dismissed; Ask itself returns at once. The line being typed comes
// back after it. Asking wakes a program that draws on [Log.Changed], as output
// does.
//
// A key answers only once the last row of the question has been drawn, so the
// Model has to know its size: see [Model.SetSize]. And 400 ms must have passed
// since the question was first drawn, and since the last key that came to it and
// did nothing. So a line typed at a question answers nothing, unless it begins
// with an answer's key. Keys that scroll, those in Options.Reserved, those that
// act on a selection, and one without a name, such as shift by itself, do not
// start the 400 ms again. Esc does not wait for the last row: after the 400 ms it
// gives the answer that has esc, or else dismisses the question. Ctrl+c dismisses
// it at any time. Ask belongs to the UI goroutine, as Update does.
func (m *Model) Ask(q Question) {
	m.questions = append(m.questions, newAsked(q))
	m.Log.Wake()
}

// Asking returns the text of the question showing, if there is one. A program
// can use it to open a hidden console, or to report that it waits for someone.
func (m *Model) Asking() (text string, ok bool) {
	if q := m.asking(); q != nil {
		return q.text(), true
	}
	return "", false
}

// Popup returns how many rows a list, a menu or a question takes above the
// prompt, at the size given to SetSize, and whether it takes the scrolling
// keys. Unlike PromptScreen it is not for drawing, and so does not count as
// showing the question.
func (m *Model) Popup() (rows int, scrolls bool) {
	if !m.sized() {
		return 0, false
	}
	var s Screen
	q := m.popup(&s)
	title, list := listRegion(s, m.viewW, m.viewH-1)
	rows = len(list)
	if title != nil {
		rows++
	}
	return rows, q != nil && m.rowsOf(q).scrolls()
}

// asking returns the question that shows, nil when there is none, after dropping
// those that no longer want an answer, wherever in the queue they are.
func (m *Model) asking() *asked {
	for i := 0; i < len(m.questions); {
		if q := m.questions[i]; q.live != nil && !q.live() {
			m.drop(q)
		} else {
			i++
		}
	}
	if len(m.questions) == 0 {
		return nil
	}
	return m.questions[0]
}

// drop takes q out of the queue.
func (m *Model) drop(q *asked) {
	m.questions = slices.DeleteFunc(m.questions, func(p *asked) bool { return p == q })
	if q.drawn { // only the first is, so the timer is q's
		m.stopWake()
	}
}

func (m *Model) stopWake() {
	if m.askWake != nil {
		m.askWake.Stop()
		m.askWake = nil
	}
}

func (m *Model) now() time.Time {
	if m.opts.Now != nil {
		return m.opts.Now()
	}
	return time.Now()
}

// startWait starts q's askSettle, again if it was running or over. At its end the
// program is woken, to draw the answers as open.
func (m *Model) startWait(q *asked) {
	q.since, q.waited = m.now(), false
	m.stopWake()
	m.askWake = time.AfterFunc(askSettle, m.Log.Wake)
}

// unshow makes q, the first in the queue, count as not drawn yet. What was read
// of it stays read.
func (m *Model) unshow(q *asked) {
	q.drawn, q.waited = false, false
	m.stopWake()
}

// waitOver reports whether q's askSettle is over. Once it is, it stays so until
// startWait.
func (m *Model) waitOver(q *asked) bool {
	if q.drawn && !q.waited {
		q.waited = m.now().Sub(q.since) >= askSettle
	}
	return q.waited
}

// wrap returns q's rows at the width given to SetSize.
func (m *Model) wrap(q *asked) *wrapped {
	if q.kept == nil || q.kept.w != m.viewW {
		q.kept = wrapLines(q.screenLines(), m.viewW)
	}
	return q.kept
}

// askedRows is which rows of a question show: shown of all from top.
type askedRows struct{ all, shown, top int }

func (r askedRows) scrolls() bool { return r.all > r.shown }
func (r askedRows) below() int    { return r.all - r.shown - r.top }

// rowsOf is which rows of q the layout shows at the size given to SetSize: none
// until it is.
func (m *Model) rowsOf(q *asked) askedRows {
	if !m.sized() {
		return askedRows{}
	}
	all := len(m.wrap(q).rows)
	top, n := questionWindow(all, q.top, m.viewH-1)
	return askedRows{all, n, top}
}

// scrollQuestion scrolls the question that shows, if it does not fit, by what
// delta returns for a page of it, and reports whether there is one. One that has
// not been drawn stays at its start.
func (m *Model) scrollQuestion(delta func(page int) int) bool {
	q := m.asking()
	if q == nil {
		return false
	}
	r := m.rowsOf(q)
	if !r.scrolls() {
		return false
	}
	if q.drawn && r.shown > 0 {
		q.top = max(0, min(r.top+delta(max(1, r.shown-1)), r.all-r.shown))
	}
	return true
}

// questionPrompt is the prompt's row while q shows in the frame being made,
// which counts as drawing it.
func (m *Model) questionPrompt(q *asked) Line {
	r := m.rowsOf(q)
	// In one column the layout leaves out the characters that take two.
	fits := r.shown > 0 && m.viewW > 1
	if fits {
		if !q.drawn {
			q.drawn = true
			m.startWait(q)
		}
		if r.below() == 0 {
			q.ended = true
		}
	}

	open := q.ended && m.waitOver(q)
	var l Line
	add := func(text string, role Role) {
		if !open {
			role = RoleMuted
		}
		if text != "" {
			l = append(l, Span{Text: text, Role: role})
		}
	}
	sep := ""
	note := func(text string) {
		add(sep+text, RoleMuted)
		sep = " · "
	}
	key := func(name, label string) {
		add(sep, RoleMuted)
		add(name, RoleAccent)
		add(" "+label, RoleNormal)
		sep = " · "
	}
	if n := len(m.questions) - 1; n > 0 {
		note(strconv.Itoa(n) + " waiting")
	}
	switch {
	case !m.sized():
		note("no size: call SetSize")
	case !fits:
		note("no room to show it")
	case r.below() > 0:
		key(keyNames[KeyPgDown], strconv.Itoa(r.below())+" more")
	}
	for _, a := range q.answers {
		key(cleanLine(a.Keys[0]), a.Label)
	}
	add(" ", RoleNormal)
	return l
}

// questionKey gives k to the question that shows, which takes every key, and
// reports whether there is one.
func (m *Model) questionKey(k Key) bool {
	q := m.asking()
	if m.shown != nil && m.shown != q {
		m.shown = nil // it has gone since the frame, and k was meant for it
		return true
	}
	if q == nil {
		return false
	}
	if !k.Paste && !k.Repeat && k.Mod == ModCtrl && k.Code == 'c' {
		m.answered(q, k, "", "no answer") // at any time, so that there is always a way out
		return true
	}
	if m.scrollKeys(k) || !q.drawn || nameless(k) {
		return true
	}
	esc := k.Mod == 0 && k.Code == KeyEsc
	switch a, ok := q.answer(k); {
	case k.Paste, k.Repeat, !m.waitOver(q):
	case ok && (esc || q.ended):
		m.answered(q, k, a.ID, a.Label)
		return true
	case esc:
		m.answered(q, k, "", "no answer")
		return true
	}
	m.startWait(q) // one rule for every key that does nothing: it may be part of a line
	return true
}

// nameless reports whether k is a key that has no name here. Where all keys are
// reported, shift is such a one, before each capital.
func nameless(k Key) bool { return k.Code == 0 && k.Text == "" && !k.Paste }

// stillHeld reports whether k is a repeat of the key that ended a question, which
// has done all it was pressed for. Another key, or that one pressed anew, ends
// this. The case and the modifiers may change while it is held.
func (m *Model) stillHeld(k Key) bool {
	if nameless(k) {
		return false
	}
	m.holding = m.holding && k.Repeat && unicode.ToLower(k.Code) == unicode.ToLower(m.heldKey)
	return m.holding
}

// answered ends q, by the key k, with the answer that has id, "" for none, logged
// as label.
func (m *Model) answered(q *asked, k Key, id, label string) {
	m.heldKey, m.holding = k.Code, true
	m.drop(q)
	m.shown = nil
	m.Log.follow()
	m.Log.Add(KindInfo, q.text()+" "+label)
	var err error
	if q.done != nil {
		err = q.done(id)
	}
	m.finish(err)
}
