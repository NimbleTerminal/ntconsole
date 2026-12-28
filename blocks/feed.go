// Copyright (c) 2026 Neomantra Corp.

package blocks

import (
	"bytes"
	"slices"
	"strconv"
	"strings"
	"sync"
	"unicode/utf8"

	"nimbleterminal.dev/ntconsole"
	"nimbleterminal.dev/ntconsole/internal/cells"
)

// State is how the work a block stands for is going. The numbers will not
// change.
type State uint8

// States.
const (
	None    State = iota // no mark
	Running              // …
	Done                 // ✓
	Failed               // ✗
	Skipped              // –
	numStates
)

// String names the state: "none", "running", "done", "failed" or "skipped".
func (s State) String() string {
	switch s {
	case None:
		return "none"
	case Running:
		return "running"
	case Done:
		return "done"
	case Failed:
		return "failed"
	case Skipped:
		return "skipped"
	}
	return "state(" + strconv.Itoa(int(s)) + ")"
}

// Info is what a [Block] shows beside its text.
type Info struct {
	// Title is the block's row, which a click on it opens and closes. A block
	// added without one is plain text that never closes. Text from elsewhere
	// belongs in About, which is cleaned as a question is: in a title, a control
	// sequence that is not ended can hide the rest.
	Title string
	// About is drawn after the title, with " · " between them: what this one is
	// about, among others with the same title. In a row that neighbors share,
	// at [Summary], it is left out, so that equal titles are counted there. A
	// row too narrow for all is cut at its end, the title last, and ends with
	// "…" then. A block without a title shows none. It is cleaned as the text of
	// an [ntconsole.Question] is, since it may be what somebody else asked for.
	About string
	// Note is drawn at the right end of the title's row, such as "61%". It ends
	// with "…" where only a part of it fits beside the title, and is left out
	// where no part does, so a missing note should mean nothing.
	Note string
	// State is drawn as a mark before the title.
	State State
	// Open is whether the block is open at Normal, until it is opened or
	// closed by hand.
	Open bool
	// Role is the role of the text given to [Block.Write] from now on, in the
	// middle of a line too.
	Role ntconsole.Role
}

// clean is i with nothing in it that could disturb a row.
func (i Info) clean() Info {
	i.Title = cells.Sanitize(cells.OneLine(i.Title))
	i.About = cells.CleanForeign(i.About)
	i.Note = cells.Sanitize(cells.OneLine(i.Note))
	if i.State >= numStates {
		i.State = None
	}
	return i
}

// defaultFeedMax is the most lines a Feed holds unless Options.LogMax says
// another number.
const defaultFeedMax = 10000

// Feed holds the blocks a [Console] shows, oldest first. It and its blocks are
// safe to use from any goroutine, and a change to them wakes the program
// through [ntconsole.Log.Changed].
//
// It holds at most Options.LogMax lines, a title counting as one. Past that,
// the oldest lines go, and a title goes with the last line under it. The newest
// block always keeps its title and a line, which are two under a limit of one.
type Feed struct {
	max  int
	wake func() // called after a change, without the lock

	// mu guards everything below, and the blocks. The log calls logged with
	// its own lock held, so nothing may call the log while holding this one.
	mu     sync.Mutex
	blocks []*Block // their ids go up by one
	nextID int
	lines  int    // the sum of the blocks' costs
	out    *Block // the plain block the log's next line goes to; nil to begin one
	// While a question has a key: how the line that logs its answer begins;
	// else empty.
	answerPrefix string
	echoes       int // the entered lines and the answers logged so far
	opens        int // how often a change of an Info has opened a block

	// The log's unfinished lines as the Console last saw them, and those of
	// them that have ended since.
	pending []ntconsole.Entry
	ended   []endedLine

	// While the Console asks the log for them anew: the identity of each line
	// logged since it began to.
	asking bool
	late   []ntconsole.Entry
}

// endedLine is a line that was the i-th unfinished one, and is now at a place
// in the feed.
type endedLine struct {
	i  int
	at place
}

// identity is what tells an unfinished line of the log from any other, however
// it goes on: all of the entry but what can be seen of it.
func identity(e ntconsole.Entry) ntconsole.Entry {
	e.Kind, e.Text = 0, ""
	return e
}

// expect is called before the log is asked for its unfinished lines, which are
// then given to sees. The feed cannot be locked for both.
func (f *Feed) expect() {
	f.mu.Lock()
	f.asking = true
	f.mu.Unlock()
}

// sees takes the unfinished lines that there are now, and moves anchors to
// where their lines have gone since it was last called. A line can end after now
// was asked for: it is in the feed already, and is left out of what is
// returned. The caller holds f.mu.
func (f *Feed) sees(now []ntconsole.Entry, anchors ...*anchor) []ntconsole.Entry {
	if len(f.late) > 0 {
		now = slices.DeleteFunc(now, func(e ntconsole.Entry) bool { return slices.Contains(f.late, identity(e)) })
	}
	f.asking, f.late = false, f.late[:0]
	for _, a := range anchors {
		if was := a.p.line; a.p.block == pendingBlock && was < len(f.pending) {
			a.p.line = len(now) // none of them, if the log was cleared
			id := identity(f.pending[was])
			if i := slices.IndexFunc(now, func(e ntconsole.Entry) bool { return identity(e) == id }); i >= 0 {
				a.p.line = i
			}
			for _, l := range f.ended {
				if l.i == was {
					a.p, a.from = l.at, 0
				}
			}
		}
		if b := f.at(a.p.block); b != nil && a.p.line >= 0 {
			if a.p.line < b.fresh { // replaced: the line that stands where it did
				a.p.line = max(b.base, b.base+a.p.line-a.from)
			}
			a.from = b.base
		}
	}
	f.pending, f.ended = now, f.ended[:0]
	return now
}

// newFeed returns a Feed that holds max lines, 10,000 when that is zero or
// less, and calls wake after every change made through its methods.
func newFeed(max int, wake func()) *Feed {
	if max <= 0 {
		max = defaultFeedMax
	}
	return &Feed{max: max, wake: wake}
}

// Block is one part of a [Feed]: a title with some text under it, or only the
// text. Its methods are safe to use from any goroutine. Once it has left the
// feed, dropped by the limit or cleared, it has no text, and changing it does
// nothing.
type Block struct {
	feed   *Feed
	id     int
	titled bool // settled when it is added

	// Guarded by feed.mu.
	gone  bool
	info  Info
	text  []textLine // the lines held, the unfinished one last
	base  int        // the number of text[0]; it only goes up, so a number never names two lines
	lost  int        // lines dropped by the limit
	part  []byte     // the unfinished line as it was written
	roles []roleFrom // the roles it was written in
	begun bool       // text ends in an unfinished line
	stale bool       // which is not up to date with part
	fresh int        // the base after the last Replace: the lines before it were replaced
	hand  int8       // opened (1) or closed (-1) by hand, or 0
	run   *run       // the titled blocks it is among; nil for a plain one
}

// textLine is one line of a block's text. It does not change once it is
// finished, and gen tells an unfinished one's texts apart.
type textLine struct {
	line ntconsole.Line
	mark int // bytes at its start drawn again on every row
	gen  int
}

// roleFrom is the role of an unfinished line from its byte at on.
type roleFrom struct {
	at   int
	role ntconsole.Role
}

// run is a stretch of blocks with titles and no plain one between them. It is
// kept up to date by counting, so that drawing its shared row does not go
// through its blocks.
type run struct {
	first, n int            // the first one's id, and how many
	states   [numStates]int // how many are in each state
	titles   []titleCount   // each different title, in the order they first came
	open     bool           // its shared row is open
}

type titleCount struct {
	title string
	n     int
}

// Add adds a block after the others.
func (f *Feed) Add(i Info) *Block {
	b := &Block{feed: f, info: i.clean()}
	b.titled = b.info.Title != ""
	f.mu.Lock()
	f.out = nil // what is logged from now on goes after this block
	f.push(b)
	f.fit()
	f.mu.Unlock()
	f.wake()
	return b
}

// Blocks returns the blocks held, oldest first: those added, and the plain
// ones made of what the log was given.
func (f *Feed) Blocks() []*Block {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]*Block(nil), f.blocks...)
}

// push appends b. The caller holds f.mu, and calls fit afterwards.
func (f *Feed) push(b *Block) {
	b.id = f.nextID
	f.nextID++
	if b.titled {
		if n := len(f.blocks); n > 0 && f.blocks[n-1].titled {
			b.run = f.blocks[n-1].run
		} else {
			b.run = &run{first: b.id}
		}
		b.run.n++
		b.run.states[b.info.State]++
		b.run.count(b.info.Title)
	}
	f.blocks = append(f.blocks, b)
	f.lines += b.cost()
}

// fit drops what is over the limit. The caller holds f.mu.
func (f *Feed) fit() {
	for f.lines > f.max {
		b, over := f.blocks[0], f.lines-f.max
		if over >= len(b.text) && len(f.blocks) > 1 {
			f.drop()
			continue
		}
		n := min(over, len(b.text)-1) // the last block keeps a line, even under a limit of one
		if n <= 0 {
			return
		}
		clear(b.text[:n])
		b.text = b.text[n:]
		b.base += n
		b.lost += n
		f.lines -= n
	}
}

// drop takes the oldest block out. The caller holds f.mu.
func (f *Feed) drop() {
	b := f.blocks[0]
	f.lines -= b.cost()
	f.blocks[0] = nil
	f.blocks = f.blocks[1:]
	if f.out == b {
		f.out = nil
	}
	if r := b.run; r != nil {
		r.first++
		r.n--
		r.states[b.info.State]--
		r.uncount(b.info.Title)
	}
	b.gone, b.begun, b.stale = true, false, false
	b.text, b.part, b.roles, b.run = nil, nil, nil, nil
}

// clear drops every block.
func (f *Feed) clear() {
	f.mu.Lock()
	for len(f.blocks) > 0 {
		f.drop()
	}
	f.mu.Unlock()
	f.wake()
}

// logged adds a line of the log: an entered or remote line as a plain block by
// itself, any other to the plain block that began after the last of those. The
// log calls it, with its lock held, and then signals its change itself.
func (f *Feed) logged(e ntconsole.Entry) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if e.Kind == ntconsole.KindEcho || f.answerPrefix != "" && e.Kind == ntconsole.KindInfo && strings.HasPrefix(e.Text, f.answerPrefix) {
		f.echoes++
	}
	alone := e.Kind == ntconsole.KindEcho || e.Kind == ntconsole.KindRemote
	if alone || f.out == nil {
		f.out = &Block{feed: f}
		f.push(f.out)
	}
	b := f.out
	b.edit(func() {
		b.end()
		b.text = append(b.text, textLine{
			line: ntconsole.Line{{Text: e.Text, Role: e.Kind.Role()}},
			mark: len(e.Mark()),
		})
	})
	if f.asking {
		f.late = append(f.late, identity(e))
	}
	for i, was := range f.pending {
		if identity(was) == identity(e) {
			f.ended = append(f.ended, endedLine{i, place{b.id, b.base + len(b.text) - 1}})
		}
	}
	if alone {
		f.out = nil
	}
}

// at returns the block with an id, nil when it is gone. The caller holds f.mu.
func (f *Feed) at(id int) *Block {
	if len(f.blocks) == 0 {
		return nil
	}
	i := id - f.blocks[0].id
	if i < 0 || i >= len(f.blocks) {
		return nil
	}
	return f.blocks[i]
}

// cost is the lines b counts as against the limit. One with nothing in it
// counts too, or they could pile up for ever.
func (b *Block) cost() int {
	if b.titled {
		return 1 + len(b.text)
	}
	return max(1, len(b.text))
}

// edit runs fn, which changes b's text, and keeps to the limit. The caller
// holds feed.mu.
func (b *Block) edit(fn func()) {
	was := b.cost()
	fn()
	b.feed.lines += b.cost() - was
	b.feed.fit()
}

// change is edit for a caller without the lock, and wakes the program. It does
// nothing once b is gone.
func (b *Block) change(fn func()) {
	if b.changed(fn) {
		b.feed.wake()
	}
}

func (b *Block) changed(fn func()) bool {
	b.feed.mu.Lock()
	defer b.feed.mu.Unlock() // fn may be the program's, and panic
	if b.gone {
		return false
	}
	b.edit(fn)
	return true
}

// Write adds text, in the role Info.Role. It can be given part of a line: the
// part shows at once, and a later Write goes on with it. Control sequences and
// control characters are removed, as in the log. The error is always nil.
func (b *Block) Write(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	b.change(func() {
		for p := p; len(p) > 0; {
			i := bytes.IndexByte(p, '\n')
			piece := p
			if i >= 0 {
				piece = p[:i]
			}
			if !b.begun {
				b.text = append(b.text, textLine{})
				b.begun = true
			}
			if n := len(b.roles); n == 0 || b.roles[n-1].role != b.info.Role {
				b.roles = append(b.roles, roleFrom{len(b.part), b.info.Role})
			}
			b.part = append(b.part, piece...)
			b.stale = true
			if i < 0 {
				break
			}
			b.end()
			p = p[i+1:]
		}
	})
	return len(p), nil
}

// Append adds lines with roles of their own, such as code or a diff, after
// ending a line that Write began. A line break in one starts another line.
func (b *Block) Append(lines ...ntconsole.Line) {
	b.change(func() {
		b.end()
		b.text = appendLines(b.text, lines)
	})
}

// Replace puts lines in place of the text, a line that Write began included.
// A line break in one starts another line.
func (b *Block) Replace(lines ...ntconsole.Line) {
	b.change(func() {
		b.base += len(b.text)
		b.fresh = b.base
		b.lost = 0
		b.part, b.roles, b.begun, b.stale = nil, nil, false, false
		b.text = appendLines(nil, lines)
	})
}

// Update changes the block's Info: several fields, seen as one change. A title
// can be changed, but not added to a plain block or taken from one that has it.
//
// fn runs with the feed locked, so it must be quick, and it must not use the
// feed or its blocks, nor print to the log, which passes its lines on to the
// feed: with [ntconsole.Log.Add], Ctx.Out or any other writer of it. Each of
// those would wait for ever.
func (b *Block) Update(fn func(*Info)) {
	b.change(func() {
		i := b.info
		fn(&i)
		i = i.clean()
		if !b.titled || i.Title == "" {
			i.Title = b.info.Title
		}
		if r := b.run; r != nil {
			r.states[b.info.State]--
			r.states[i.State]++
			r.rename(b.info.Title, i.Title)
		}
		if i.Open && !b.info.Open {
			b.feed.opens++
		}
		b.info = i
	})
}

// Info returns what the block shows beside its text.
func (b *Block) Info() Info {
	b.feed.mu.Lock()
	defer b.feed.mu.Unlock()
	return b.info
}

// Text returns the block's text, whether it is open or not. It is empty once
// the block has left the feed.
func (b *Block) Text() string {
	b.feed.mu.Lock()
	defer b.feed.mu.Unlock()
	return b.plainText()
}

// plainText is Text for a caller that holds feed.mu.
func (b *Block) plainText() string {
	var out strings.Builder
	for i := range b.text {
		if i > 0 {
			out.WriteByte('\n')
		}
		for _, sp := range b.at(i).line {
			out.WriteString(sp.Text)
		}
	}
	return out.String()
}

// at returns the i-th line held. The caller holds feed.mu.
func (b *Block) at(i int) textLine {
	if b.stale && i == len(b.text)-1 {
		b.refresh()
	}
	return b.text[i]
}

// refresh brings the unfinished line up to date with what was written of it.
// It keeps the raw bytes, because a control sequence or a character may have
// been split between two writes, and it waits until the line is needed,
// because each time it goes through all of them.
func (b *Block) refresh() {
	ln := &b.text[len(b.text)-1]
	text, at := cells.Sanitize(string(b.part)), 0
	ln.line = make(ntconsole.Line, 0, len(b.roles))
	for i, r := range b.roles {
		end := len(text)
		if i+1 < len(b.roles) {
			end = max(at, common(text, cells.Sanitize(string(b.part[:b.roles[i+1].at]))))
		}
		if end > at {
			ln.line = append(ln.line, ntconsole.Span{Text: text[at:end], Role: r.role})
			at = end
		}
	}
	ln.gen++
	b.stale = false
}

// common is how many bytes a and b both begin with, in whole characters of a.
func common(a, b string) int {
	n := 0
	for n < len(a) && n < len(b) && a[n] == b[n] {
		n++
	}
	for n > 0 && n < len(a) && !utf8.RuneStart(a[n]) {
		n--
	}
	return n
}

// end finishes a line that Write began. The caller holds feed.mu.
func (b *Block) end() {
	if b.stale {
		b.refresh()
	}
	b.part, b.roles, b.begun = nil, nil, false
}

// appendLines appends lines to dst, cleaned and split at line breaks. It
// copies them: the program may use its own again.
func appendLines(dst []textLine, lines []ntconsole.Line) []textLine {
	for _, l := range lines {
		var cur ntconsole.Line
		for _, sp := range l {
			for {
				piece, rest, more := strings.Cut(sp.Text, "\n")
				if piece = cells.Sanitize(piece); piece != "" {
					cur = append(cur, ntconsole.Span{Text: piece, Role: sp.Role})
				}
				if !more {
					break
				}
				dst = append(dst, textLine{line: cur})
				cur, sp.Text = nil, rest
			}
		}
		dst = append(dst, textLine{line: cur})
	}
	return dst
}

// count counts one more block with title.
func (r *run) count(title string) {
	for i := range r.titles {
		if r.titles[i].title == title {
			r.titles[i].n++
			return
		}
	}
	r.titles = append(r.titles, titleCount{title, 1})
}

// uncount counts one block with title less.
func (r *run) uncount(title string) {
	for i := range r.titles {
		if r.titles[i].title != title {
			continue
		}
		if r.titles[i].n--; r.titles[i].n == 0 {
			r.titles = append(r.titles[:i], r.titles[i+1:]...)
		}
		return
	}
}

// rename counts a block whose title changed. A title that only it had keeps
// its place, so that one that counts up does not move about.
func (r *run) rename(from, to string) {
	if from == to {
		return
	}
	at := -1
	for i, t := range r.titles {
		if t.title == to {
			r.titles[i].n++
			r.uncount(from)
			return
		}
		if t.title == from {
			at = i
		}
	}
	if at >= 0 && r.titles[at].n == 1 {
		r.titles[at].title = to
		return
	}
	r.uncount(from)
	r.titles = append(r.titles, titleCount{to, 1})
}

// state is the state its shared row shows.
func (r *run) state() State {
	for _, s := range []State{Running, Failed, Done, Skipped} {
		if r.states[s] > 0 {
			return s
		}
	}
	return None
}

// title is the title of its shared row, of the first most different titles, or
// of all of them when most is zero.
func (r *run) title(most int) string {
	ts := r.titles
	if most > 0 && len(ts) > most {
		ts = ts[:most]
	}
	var out strings.Builder
	out.Grow(titlesLen(ts))
	for i, t := range ts {
		if i > 0 {
			out.WriteString(", ")
		}
		out.WriteString(t.title)
		if t.n > 1 {
			out.WriteString(" ×" + strconv.Itoa(t.n))
		}
	}
	return out.String()
}

// titlesLen is the length of the title that ts make.
func titlesLen(ts []titleCount) int {
	n := max(0, len(", ")*(len(ts)-1))
	for _, t := range ts {
		n += len(t.title)
		if t.n > 1 {
			n += len(" ×")
			for c := t.n; c > 0; c /= 10 {
				n++
			}
		}
	}
	return n
}

// note is the note of its shared row: how many failed, if any did.
func (r *run) note() string {
	if n := r.states[Failed]; n > 0 {
		return strconv.Itoa(n) + " failed"
	}
	return ""
}
