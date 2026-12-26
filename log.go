// Copyright (c) 2026 Neomantra Corp.

package ntconsole

import (
	"bytes"
	"io"
	"slices"
	"strconv"
	"strings"
	"sync"

	"nimbleterminal.dev/ntconsole/internal/cells"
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

// Mark returns the start of e.Text that is drawn again at the start of every
// row the line wraps onto (see [Log.AddMarked]), "" for none.
func (e Entry) Mark() string { return e.Text[:e.mark] }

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

// Role returns the role the text of an entry of this kind is drawn with.
func (k Kind) Role() Role {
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
// job, so the Log's own scrolling counts entries, not wrapped rows (a [Model]
// that knows its size scrolls by rows: see [Model.SetSize]). The unterminated line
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
	back    bool         // the view is scrolled back, to bottom; else it follows
	bottom  logPos       // the last row shown when scrolled back
	partial []*logWriter // writers with an unterminated line, by when it began
	changed chan struct{}
	// observers are called with each committed line (see Observe), in the
	// order they were added.
	observers []*func(Entry)
}

// logPos is a row of the log's text: a line's id (see Log.textAt), kept
// while lines come and go around it, and the row (from 0) of those the line
// wraps onto at the width drawn, or wholeLine for its last one.
type logPos struct{ id, row int }

const wholeLine = -1

// NewLog returns a Log that keeps the newest max entries. A max of zero or
// less means 1000.
func NewLog(max int) *Log {
	if max <= 0 {
		max = defaultLogMax
	}
	return &Log{max: max, changed: make(chan struct{}, 1)}
}

// Changed returns a channel with a buffer of one that receives a value after
// every change. Signals coalesce, and signalling never blocks.
func (l *Log) Changed() <-chan struct{} { return l.changed }

// Wake sends the signal of [Log.Changed] without a change to the log, for
// something drawn beside it that has changed. It takes no lock, so it may be
// called from anywhere, an observer (see [Log.Observe]) included.
func (l *Log) Wake() { l.signal() }

func (l *Log) signal() {
	select {
	case l.changed <- struct{}{}:
	default:
	}
}

// Add appends text as one entry per line. Newlines split entries, a single
// trailing newline does not add an empty one, a tab becomes a space, and
// control sequences, \r and other control characters are stripped. The log's
// text is always UTF-8: other bytes are dropped or become U+FFFD.
func (l *Log) Add(kind Kind, text string) { l.AddMarked(kind, "", text) }

// AddMarked is Add with each line starting with mark, which renderers draw
// again at the start of every row the line wraps onto, so no row of it can
// pass for a row of another line. The mark is part of the entry's Text, and
// is sanitized as the text is.
func (l *Log) AddMarked(kind Kind, mark, text string) {
	text = strings.TrimSuffix(text, "\n")
	mark = cells.Sanitize(mark)
	l.mu.Lock()
	defer l.mu.Unlock()
	for {
		i := strings.IndexByte(text, '\n')
		if i < 0 {
			l.pushMarked(kind, mark, cells.Sanitize(text), -1)
			break
		}
		l.pushMarked(kind, mark, cells.Sanitize(text[:i]), -1)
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
}

// Observe calls fn with every line the log commits from now on, in order:
// each line of an [Log.Add], and each line a writer completes (its newline,
// or the flush when its command ends). A writer's unterminated line is not
// passed until it is committed. fn runs on the goroutine that wrote, with
// the log's lock held, so it must be quick, must not block and must not call
// the Log, but for [Log.Wake]. The returned func stops it; it is safe to call
// more than once.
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
	l.buf, l.head, l.n = nil, 0, 0
	l.back, l.bottom = false, logPos{}
	l.signal()
}

// Scroll handles a scrolling key and reports whether it was used. pgup and
// pgdown move page entries, shift+up and shift+down one, ctrl+home goes to
// the oldest entry and ctrl+end resumes following. Paging past the newest
// entry also resumes following.
func (l *Log) Scroll(k Key, page int) bool {
	delta, ok := scrollKey(k, page)
	if ok {
		l.ScrollBy(delta)
	}
	return ok
}

// scrollAll is a distance past either end of any log.
const scrollAll = 1 << 30

// scrollKey is how far a scrolling key moves the view when a page is page:
// back when negative, and scrollAll for an end of the log. ok is false for
// any other key.
func scrollKey(k Key, page int) (delta int, ok bool) {
	page = max(1, page)
	switch {
	case k.Paste:
		return 0, false
	case k.Mod == 0 && k.Code == KeyPgUp:
		return -page, true
	case k.Mod == 0 && k.Code == KeyPgDown:
		return page, true
	case k.Mod == ModShift && k.Code == KeyUp:
		return -1, true
	case k.Mod == ModShift && k.Code == KeyDown:
		return 1, true
	case k.Mod == ModCtrl && k.Code == KeyHome:
		return -scrollAll, true
	case k.Mod == ModCtrl && k.Code == KeyEnd:
		return scrollAll, true
	}
	return 0, false
}

// ScrollBy scrolls the view delta entries: back (older) when negative,
// forward when positive. Scrolling past the newest entry resumes following.
func (l *Log) ScrollBy(delta int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	cur := l.n // the entries shown
	if l.back {
		cur = 1 // the oldest, if the line the view was at has left the log
		for i, ln := range l.orderLocked() {
			if ln.id == l.bottom.id {
				cur = i + 1
				break
			}
		}
	}
	next := max(1, cur+delta)
	if next >= l.n {
		l.moveLocked(logPos{}, false, true)
		return
	}
	l.moveLocked(logPos{id: l.at(next - 1).id, row: wholeLine}, true, true)
}

// moveLocked scrolls the view back to p, or resumes following when back is
// false, and signals when asked and that is a change. The caller holds l.mu.
func (l *Log) moveLocked(p logPos, back, signal bool) {
	if back == l.back && p == l.bottom {
		return
	}
	l.back, l.bottom = back, p
	if signal {
		l.signal()
	}
}

// follow shows the newest entries from now on.
func (l *Log) follow() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.moveLocked(logPos{}, false, true)
}

// scrollTo makes p the last row shown.
func (l *Log) scrollTo(p logPos, signal bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.moveLocked(p, true, signal)
}

// position returns every line, as order does, and the last row shown when
// the view is scrolled back.
func (l *Log) position() (lines []logLine, bottom logPos, back bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.orderLocked(), l.bottom, l.back
}

// Lines returns the entries up to the one scrolled to, oldest first, as lines
// of one span each, and whether the view is following the newest entry.
// Renderers fill from the bottom up, wrapping as they go, and when not
// following draw a "more below" marker on the last row. When following, the
// unterminated lines of writers come last, in the order they began.
func (l *Log) Lines() (lines []Line, following bool) {
	v := l.view()
	return v.lines, v.following
}

// logView is what a Log shows: [Log.Lines], with the id (see [Log.textAt])
// and the mark's length of each line, and how many of the last line's rows
// are shown, 0 for all of them.
type logView struct {
	lines      []Line
	following  bool
	ids, marks []int
	lastRows   int
}

func (l *Log) view() logView {
	l.mu.Lock()
	defer l.mu.Unlock()
	all := l.orderLocked()
	v := logView{following: !l.back}
	if l.back {
		end := min(1, len(all)) // the oldest, if the line scrolled to has left the log
		for i, ln := range all {
			if ln.id == l.bottom.id {
				end, v.lastRows = i+1, l.bottom.row+1
				break
			}
		}
		all = all[:end]
	}
	v.lines = make([]Line, len(all))
	v.ids = make([]int, len(all))
	v.marks = make([]int, len(all))
	for i, ln := range all {
		v.lines[i] = Line{{Text: ln.text, Role: ln.kind.Role()}}
		v.ids[i], v.marks[i] = ln.id, ln.mark
	}
	return v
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

// Pending returns the lines that writers have not ended yet and that have
// text, in the order they began. [Log.Lines] shows them after the entries. It
// is nil, and costs nothing, when there are none.
func (l *Log) Pending() []Entry {
	l.mu.Lock()
	defer l.mu.Unlock()
	var out []Entry
	for _, w := range l.partial {
		if t := cells.Sanitize(string(w.partial)); t != "" {
			out = append(out, Entry{Kind: w.kind, Text: t, id: w.id})
		}
	}
	return out
}

// logLine is one line of the log's whole content: an entry or a writer's
// unterminated line.
type logLine struct {
	id   int
	text string
	mark int // as in Entry
	kind Kind
}

// order returns every line in the order they are drawn: the entries, oldest
// first, then the writers' unterminated lines with text, in the order they
// began, whatever the scroll position. A line's id is given when it begins
// (an unterminated line's at its first byte) and kept when its newline
// lands, so it names the same text while lines come and go around it.
func (l *Log) order() []logLine {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.orderLocked()
}

// orderLocked is order for a caller that holds l.mu.
func (l *Log) orderLocked() []logLine {
	out := make([]logLine, 0, l.n+len(l.partial))
	for i := range l.n {
		e := l.at(i)
		out = append(out, logLine{id: e.id, text: e.Text, mark: e.mark, kind: e.Kind})
	}
	for _, w := range l.partial {
		if t := cells.Sanitize(string(w.partial)); t != "" {
			out = append(out, logLine{id: w.id, text: t, kind: w.kind})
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
		l.push(w.kind, cells.Sanitize(string(w.partial[:i])), w.id)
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
	l.push(w.kind, cells.Sanitize(string(w.partial)), w.id)
	w.partial, w.id = nil, -1
	l.track(w, false)
	l.signal()
}
