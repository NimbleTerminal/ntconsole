// Copyright (c) 2026 Neomantra Corp.

package ntconsole

import (
	"bytes"
	"io"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/charmbracelet/x/ansi"
)

// Kind is the origin of a log entry. It picks the entry's [Role].
type Kind uint8

// Entry kinds.
const (
	KindEcho   Kind = iota // the user's own input, echoed
	KindOutput             // command output
	KindError              // command errors
	KindInfo               // console notices
	KindRemote             // input that came from elsewhere ([Model.Run]), echoed
)

// Entry is one logical line of scrollback.
type Entry struct {
	Kind Kind
	Text string

	id   int // the line's id (see Log.textAt), kept from when it began
	mark int // bytes at the start of Text drawn again on every wrapped row (see AddMarked)
}

// String names the kind: "echo", "output", "error", "info" or "remote".
func (k Kind) String() string {
	switch k {
	case KindEcho:
		return "echo"
	case KindOutput:
		return "output"
	case KindError:
		return "error"
	case KindInfo:
		return "info"
	case KindRemote:
		return "remote"
	}
	return "kind(" + strconv.Itoa(int(k)) + ")"
}

// role maps a kind to the role its text is drawn with.
func (k Kind) role() Role {
	switch k {
	case KindEcho:
		return RoleEcho
	case KindError:
		return RoleError
	case KindInfo, KindRemote:
		return RoleMuted
	}
	return RoleNormal
}

const defaultLogMax = 1000

// Log is the console's scrollback: a bounded ring of logical entries, safe
// for concurrent use. It yields semantic [Line]s; wrapping is the renderer's
// job, so scrolling counts entries, not wrapped rows. The unterminated line
// a [Log.Writer] is still writing is shown after the entries, as one more
// line, until its newline arrives; it does not count against the ring's
// capacity or the scroll position.
type Log struct {
	mu      sync.Mutex
	max     int
	buf     []Entry      // ring storage, grown up to max
	head    int          // index of the oldest entry in buf
	n       int          // number of entries held
	nextID  int          // the id the next line to begin gets
	anchor  int          // entries shown when scrolled back; < 0 means following
	partial []*logWriter // writers with an unterminated line, by when it began
	changed chan struct{}
	// observers are called with each committed line (see Observe), in the
	// order they were added.
	observers []*func(Entry)
}

// NewLog returns a Log that keeps the newest max entries. A max of zero or
// less means 1000.
func NewLog(max int) *Log {
	if max <= 0 {
		max = defaultLogMax
	}
	return &Log{max: max, anchor: -1, changed: make(chan struct{}, 1)}
}

// Changed returns a channel with a buffer of one that receives a value after
// every change. Signals coalesce, and signalling never blocks.
func (l *Log) Changed() <-chan struct{} { return l.changed }

func (l *Log) signal() {
	select {
	case l.changed <- struct{}{}:
	default:
	}
}

// sanitize removes every control sequence (SGR included), \r and the other
// control characters from one line, except that a tab becomes one space.
// Colour comes only from roles.
func sanitize(s string) string {
	s = ansi.Strip(s)
	clean := true
	for i := 0; i < len(s); i++ {
		if c := s[i]; c < 0x20 || c == 0x7f {
			clean = false
			break
		}
	}
	if clean {
		return s
	}
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case c == '\t':
			b.WriteByte(' ')
		case c >= 0x20 && c != 0x7f:
			b.WriteByte(c)
		}
	}
	return b.String()
}

// Add appends text as one entry per line. Newlines split entries, a single
// trailing newline does not add an empty one, a tab becomes a space, and
// control sequences, \r and other control characters are stripped.
func (l *Log) Add(kind Kind, text string) { l.AddMarked(kind, "", text) }

// AddMarked is Add with each line starting with mark, which renderers draw
// again at the start of every row the line wraps onto, so no row of it can
// pass for a row of another line. The mark is part of the entry's Text, and
// is sanitized as the text is.
func (l *Log) AddMarked(kind Kind, mark, text string) {
	text = strings.TrimSuffix(text, "\n")
	mark = sanitize(mark)
	l.mu.Lock()
	defer l.mu.Unlock()
	for {
		i := strings.IndexByte(text, '\n')
		if i < 0 {
			l.pushMarked(kind, mark, sanitize(text), -1)
			break
		}
		l.pushMarked(kind, mark, sanitize(text[:i]), -1)
		text = text[i+1:]
	}
	l.signal()
}

// push appends one already-clean entry, evicting the oldest at capacity.
// id is the line's id, given when it began as a writer's unterminated line;
// below zero it gets a new one. The caller holds l.mu.
func (l *Log) push(kind Kind, text string, id int) { l.pushMarked(kind, "", text, id) }

// pushMarked is push of mark+text, mark drawn on every wrapped row. The
// caller holds l.mu.
func (l *Log) pushMarked(kind Kind, mark, text string, id int) {
	if id < 0 {
		id = l.newID()
	}
	e := Entry{Kind: kind, Text: mark + text, id: id, mark: len(mark)}
	for _, fn := range l.observers {
		(*fn)(e)
	}
	if l.n < l.max {
		if len(l.buf) < l.max {
			// Not yet wrapped: head is 0 and buf is dense.
			l.buf = append(l.buf, e)
		} else {
			l.buf[(l.head+l.n)%l.max] = e
		}
		l.n++
		return
	}
	l.buf[l.head] = e
	l.head = (l.head + 1) % l.max
	if l.anchor > 1 {
		l.anchor-- // keep the view on the same entries
	}
}

// Observe calls fn with every line the log commits from now on, in order:
// each line of an [Log.Add], and each line a writer completes (its newline,
// or the flush when its command ends). A writer's unterminated line is not
// passed until it is committed. fn runs on the goroutine that wrote, with
// the log's lock held, so it must be quick, must not block and must not call
// the Log. The returned func stops it; it is safe to call more than once.
func (l *Log) Observe(fn func(Entry)) (stop func()) {
	p := &fn
	l.mu.Lock()
	l.observers = append(l.observers, p)
	l.mu.Unlock()
	return func() {
		l.mu.Lock()
		defer l.mu.Unlock()
		l.observers = slices.DeleteFunc(l.observers, func(o *func(Entry)) bool { return o == p })
	}
}

// at returns the i'th oldest entry. The caller holds l.mu.
func (l *Log) at(i int) Entry { return l.buf[(l.head+i)%len(l.buf)] }

// Clear removes every entry, including the unterminated lines writers are
// still writing, and resumes following.
func (l *Log) Clear() {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, w := range l.partial {
		w.partial, w.id = nil, -1
	}
	l.partial = nil
	l.buf, l.head, l.n, l.anchor = nil, 0, 0, -1
	l.signal()
}

// Scroll handles a scrolling key and reports whether it was used. pgup and
// pgdown move page entries, shift+up and shift+down one, ctrl+home goes to
// the oldest entry and ctrl+end resumes following. Paging past the newest
// entry also resumes following.
func (l *Log) Scroll(k Key, page int) bool {
	if page < 1 {
		page = 1
	}
	var delta int
	switch {
	case k.Paste:
		return false
	case k.Mod == 0 && k.Code == KeyPgUp:
		delta = -page
	case k.Mod == 0 && k.Code == KeyPgDown:
		delta = page
	case k.Mod == ModShift && k.Code == KeyUp:
		delta = -1
	case k.Mod == ModShift && k.Code == KeyDown:
		delta = 1
	case k.Mod == ModCtrl && k.Code == KeyHome:
		delta = -(1 << 30)
	case k.Mod == ModCtrl && k.Code == KeyEnd:
		delta = 1 << 30
	default:
		return false
	}
	l.ScrollBy(delta)
	return true
}

// ScrollBy scrolls the view delta entries: back (older) when negative,
// forward when positive. Scrolling past the newest entry resumes following.
func (l *Log) ScrollBy(delta int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	cur := l.anchor
	if cur < 0 {
		cur = l.n
	}
	next := cur + delta
	if next < 1 {
		next = 1
	}
	if next >= l.n {
		next = -1
	}
	if l.n == 0 {
		next = -1
	}
	if next != l.anchor {
		l.anchor = next
		l.signal()
	}
}

// Lines returns the entries up to the scroll anchor, oldest first, as lines
// of one span each, and whether the view is following the newest entry.
// Renderers fill from the bottom up, wrapping as they go, and when not
// following draw a "more below" marker on the last row. When following, the
// unterminated lines of writers come last, in the order they began.
func (l *Log) Lines() (lines []Line, following bool) {
	lines, following, _, _ = l.view()
	return lines, following
}

// view is [Log.Lines] with the id of each line (see [Log.textAt]).
func (l *Log) view() (lines []Line, following bool, ids, marks []int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	end := l.n
	if l.anchor >= 0 && l.anchor < l.n {
		end = l.anchor
	}
	lines = make([]Line, end, end+len(l.partial))
	ids = make([]int, end, end+len(l.partial))
	marks = make([]int, end, end+len(l.partial))
	for i := range lines {
		e := l.at(i)
		lines[i] = Line{{Text: e.Text, Role: e.Kind.role()}}
		ids[i], marks[i] = e.id, e.mark
	}
	if l.anchor >= 0 {
		return lines, false, ids, marks
	}
	for _, w := range l.partial {
		if text := sanitize(string(w.partial)); text != "" {
			lines = append(lines, Line{{Text: text, Role: w.kind.role()}})
			ids = append(ids, w.id)
			marks = append(marks, 0)
		}
	}
	return lines, true, ids, marks
}

// newID returns a new line id. The caller holds l.mu.
func (l *Log) newID() int {
	id := l.nextID
	l.nextID++
	return id
}

// Entries returns a copy of the entries held, oldest first. The
// unterminated lines of writers are not among them.
func (l *Log) Entries() []Entry {
	l.mu.Lock()
	defer l.mu.Unlock()
	out := make([]Entry, l.n)
	for i := range out {
		out[i] = l.at(i)
	}
	return out
}

// logLine is one line of the log's whole content: an entry or a writer's
// unterminated line.
type logLine struct {
	id   int
	text string
}

// order returns every line in the order they are drawn: the entries, oldest
// first, then the writers' unterminated lines with text, in the order they
// began, whatever the scroll position. A line's id is given when it begins
// (an unterminated line's at its first byte) and kept when its newline
// lands, so it names the same text while lines come and go around it.
func (l *Log) order() []logLine {
	l.mu.Lock()
	defer l.mu.Unlock()
	out := make([]logLine, 0, l.n+len(l.partial))
	for i := range l.n {
		e := l.at(i)
		out = append(out, logLine{e.id, e.Text})
	}
	for _, w := range l.partial {
		if t := sanitize(string(w.partial)); t != "" {
			out = append(out, logLine{w.id, t})
		}
	}
	return out
}

// textAt returns the text of the line with id, as it stands; ok is false
// for a line evicted, cleared or not there.
func (l *Log) textAt(id int) (text string, ok bool) {
	for _, ln := range l.order() {
		if ln.id == id {
			return ln.text, true
		}
	}
	return "", false
}

// Writer returns a goroutine-safe io.Writer that logs under kind. It holds an
// unterminated trailing chunk until a later write supplies its newline, but
// [Log.Lines] shows that chunk, as it grows, as a provisional last line, and
// every write signals [Log.Changed]. Each Writer buffers independently.
func (l *Log) Writer(kind Kind) io.Writer { return &logWriter{log: l, kind: kind, id: -1} }

type logWriter struct {
	log     *Log
	kind    Kind
	partial []byte // bytes after the last '\n'
	id      int    // the id of the line partial begins; -1 while there is none
}

func (w *logWriter) Write(p []byte) (int, error) {
	l := w.log
	l.mu.Lock()
	defer l.mu.Unlock()
	had := len(w.partial) > 0
	w.partial = append(w.partial, p...)
	for {
		i := bytes.IndexByte(w.partial, '\n')
		if i < 0 {
			break
		}
		l.push(w.kind, sanitize(string(w.partial[:i])), w.id)
		w.id = -1
		w.partial = w.partial[i+1:]
		had = false // what was pending is committed; a new line may begin
	}
	if len(w.partial) == 0 {
		w.partial = nil // drop the backing array of a drained buffer
	} else if w.id < 0 {
		w.id = l.newID() // a line begins: its id from now on
	}
	l.track(w, had)
	if len(p) > 0 {
		l.signal()
	}
	return len(p), nil
}

// track keeps l.partial in step with w.partial after a write or flush; had
// says whether w was listed before the write and still holds the same line.
// The caller holds l.mu.
func (l *Log) track(w *logWriter, had bool) {
	listed := slices.Index(l.partial, w)
	switch {
	case len(w.partial) == 0 && listed >= 0:
		l.partial = slices.Delete(l.partial, listed, listed+1)
	case len(w.partial) > 0 && !had && listed >= 0:
		// A new line began after a committed one: it starts last.
		l.partial = append(slices.Delete(l.partial, listed, listed+1), w)
	case len(w.partial) > 0 && listed < 0:
		l.partial = append(l.partial, w)
	}
}

// flush logs a pending unterminated chunk as a line, so output that never
// ended in a newline is not lost when a command or goroutine finishes.
func (w *logWriter) flush() {
	l := w.log
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(w.partial) == 0 {
		return
	}
	l.push(w.kind, sanitize(string(w.partial)), w.id)
	w.partial, w.id = nil, -1
	l.track(w, false)
	l.signal()
}
