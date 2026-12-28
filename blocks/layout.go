// Copyright (c) 2026 Neomantra Corp.

package blocks

import (
	"math"
	"slices"
	"strconv"

	"nimbleterminal.dev/ntconsole"
	"nimbleterminal.dev/ntconsole/internal/cells"
)

// Detail is how much a [Console] shows. The numbers will not change, so a
// program can save one.
type Detail uint8

// Levels of detail.
const (
	// Normal shows each title, and the text under it if Info.Open is set.
	Normal Detail = iota
	// Summary shows neighboring blocks with titles as one row.
	Summary
	// Verbose shows all text.
	Verbose
	numDetails
)

// String names the level: "normal", "summary" or "verbose".
func (d Detail) String() string {
	switch d {
	case Normal:
		return "normal"
	case Summary:
		return "summary"
	case Verbose:
		return "verbose"
	}
	return "detail(" + strconv.Itoa(int(d)) + ")"
}

// place names one line that can be shown: a block's id, and in it one of the
// lines below or the number of a line of its text. Places compare in the order
// they are drawn. A place stays the name of the same text while other text
// comes and goes.
type place struct{ block, line int }

const (
	lineShared = -3 // the row shared by the run that begins with this block
	lineTitle  = -2
	lineLost   = -1 // how many lines the limit has taken
)

// pendingBlock is the block of the log's unfinished lines, drawn below all
// others. Line i of it is the i-th of them.
const pendingBlock = math.MaxInt

func (p place) less(q place) bool {
	return p.block < q.block || p.block == q.block && p.line < q.line
}

// indent is how far the text of a block with a title is set in.
const indent = 2

// row is one row of a shown line.
type row struct {
	at   place
	a, b int  // the bytes of the line's text it shows
	last bool // the last of the line's rows
	// cells is what is drawn. Those that are not of the line's text, the
	// marks, the indent and the gap before a note, are Rep.
	cells []cells.Cell
}

// view is what a Console shows of a feed: which lines, in which rows. It
// is made for one operation, whose caller holds feed.mu.
type view struct {
	feed    *Feed
	detail  Detail
	w       int
	pending []ntconsole.Entry // the log's unfinished lines
	cache   *rowCache
}

// rowCache keeps where the lines in view wrap. It keeps byte ranges and not
// cells, which take some fifty times the memory of the text.
type rowCache struct{ lines map[place]*wrapped }

type wrapped struct {
	w, gen int
	text   string // of an unfinished line of the log, which has no gen
	mark   int    // the bytes at its start that are drawn on every row
	rows   []span
	used   bool // since the last sweep
}

// span is the bytes [a, b) of a line's text.
type span struct{ a, b int }

// sweep forgets the lines that were not used since the last sweep.
func (c *rowCache) sweep() {
	for p, l := range c.lines {
		if !l.used {
			delete(c.lines, p)
		}
		l.used = false
	}
}

// grouped reports whether b has a shared row above it or in its place.
func (v view) grouped(b *Block) bool {
	return v.detail == Summary && b.run != nil && b.run.n > 1
}

// hidden reports whether b is under a closed shared row.
func (v view) hidden(b *Block) bool { return v.grouped(b) && !b.run.open }

// open reports whether b's text shows, unless it is hidden.
func (v view) open(b *Block) bool {
	switch {
	case !b.titled:
		return true
	case b.hand != 0:
		return b.hand > 0
	case v.detail == Verbose:
		return true
	case v.detail == Normal, v.grouped(b):
		return b.info.Open
	}
	return false
}

// index is where the block with an id is, or would be, in feed.blocks.
func (v view) index(id int) int {
	bs := v.feed.blocks
	if len(bs) == 0 {
		return 0
	}
	return min(max(id-bs[0].id, 0), len(bs))
}

// from is the first place at or after the i-th block.
func (v view) from(i int) (place, bool) {
	for bs := v.feed.blocks; i < len(bs); i++ {
		b := bs[i]
		if v.grouped(b) {
			if b.id == b.run.first {
				return place{b.id, lineShared}, true
			}
			if !b.run.open {
				i = v.index(b.run.first+b.run.n) - 1
				continue
			}
		}
		if b.titled {
			return place{b.id, lineTitle}, true
		}
		if len(b.text) > 0 {
			return place{b.id, b.base}, true
		}
	}
	if len(v.pending) > 0 {
		return place{pendingBlock, 0}, true
	}
	return place{}, false
}

// upTo is the last place at or before the i-th block.
func (v view) upTo(i int) (place, bool) {
	for ; i >= 0; i-- {
		b := v.feed.blocks[i]
		switch {
		case v.hidden(b):
			return place{b.run.first, lineShared}, true
		case len(b.text) > 0 && v.open(b):
			return place{b.id, b.base + len(b.text) - 1}, true
		case b.titled:
			return place{b.id, lineTitle}, true
		}
	}
	return place{}, false
}

func (v view) first() (place, bool) { return v.from(0) }

func (v view) last() (place, bool) {
	if n := len(v.pending); n > 0 {
		return place{pendingBlock, n - 1}, true
	}
	return v.upTo(len(v.feed.blocks) - 1)
}

// next is the place after p, which is shown.
func (v view) next(p place) (place, bool) {
	if p.block == pendingBlock {
		p.line++
		return p, p.line < len(v.pending)
	}
	b := v.feed.at(p.block)
	if b == nil {
		return place{}, false
	}
	switch {
	case p.line == lineShared:
		if !b.run.open {
			return v.from(v.index(b.run.first + b.run.n))
		}
		return place{b.id, lineTitle}, true
	case p.line == lineTitle && v.open(b) && len(b.text) > 0:
		if b.lost > 0 {
			return place{b.id, lineLost}, true
		}
		return place{b.id, b.base}, true
	case p.line == lineLost:
		return place{b.id, b.base}, true
	case p.line >= 0 && p.line+1 < b.base+len(b.text):
		return place{b.id, p.line + 1}, true
	}
	return v.from(v.index(b.id) + 1)
}

// prev is the place before p, which is shown.
func (v view) prev(p place) (place, bool) {
	if p.block == pendingBlock {
		if p.line > 0 {
			return place{pendingBlock, p.line - 1}, true
		}
		return v.upTo(len(v.feed.blocks) - 1)
	}
	b := v.feed.at(p.block)
	if b == nil {
		return place{}, false
	}
	switch {
	case p.line > b.base:
		return place{b.id, p.line - 1}, true
	case p.line >= 0 && b.titled && b.lost > 0:
		return place{b.id, lineLost}, true
	case p.line >= lineLost && b.titled:
		return place{b.id, lineTitle}, true
	case p.line == lineTitle && v.grouped(b) && b.id == b.run.first:
		return place{b.id, lineShared}, true
	}
	return v.upTo(v.index(b.id) - 1)
}

// resolve is where to look for p now: p itself while it is shown. A line that
// is hidden becomes its title, or the shared row that is under; one that was
// dropped or replaced, the first of its block; one of a block that is gone, the
// oldest line shown. ok is false when nothing is shown.
func (v view) resolve(p place) (q place, ok bool) {
	if p.block == pendingBlock {
		if p.line < len(v.pending) {
			return p, true
		}
		return v.last()
	}
	b := v.feed.at(p.block)
	switch {
	case b == nil:
		return v.first()
	case v.hidden(b):
		return place{b.run.first, lineShared}, true
	case p.line == lineShared && v.grouped(b) && b.id == b.run.first:
		return p, true
	case b.titled && (p.line <= lineTitle || !v.open(b) || len(b.text) == 0):
		return place{b.id, lineTitle}, true
	case b.titled && p.line == lineLost && b.lost > 0:
		return p, true
	case len(b.text) == 0: // a plain block with nothing to show
		if q, ok = v.from(v.index(b.id) + 1); ok {
			return q, true
		}
		return v.last()
	}
	p.line = min(max(p.line, b.base), b.base+len(b.text)-1)
	return p, true
}

// line is the line of text at p, a line of a block's text or of the log's.
func (v view) line(p place) textLine {
	if p.block == pendingBlock {
		e := v.pending[p.line]
		return textLine{line: ntconsole.Line{{Text: e.Text, Role: e.Kind.Role()}}, mark: len(e.Mark())}
	}
	b := v.feed.at(p.block)
	return b.at(p.line - b.base)
}

// inset is how far the line at p is set in, in a view that has room for it.
func (v view) inset(p place) int {
	if b := v.feed.at(p.block); p.block != pendingBlock && b.titled && v.w > indent {
		return indent
	}
	return 0
}

// wrap is where the line at p, one of text, wraps.
func (v view) wrap(p place) *wrapped {
	ln := v.line(p)
	text := ""
	if p.block == pendingBlock {
		text = ln.line[0].Text
	}
	l := v.cache.lines[p]
	if l != nil && l.w == v.w && l.gen == ln.gen && l.text == text {
		l.used = true
		return l
	}
	l = &wrapped{w: v.w, gen: ln.gen, text: text, used: true}
	all, room := lineCells(nil, ln.line, 0, math.MaxInt), v.w-v.inset(p)
	if n := cells.Mark(all, ln.mark, room); n > 0 {
		l.mark = all[n-1].Off + all[n-1].N
	}
	end := 0
	for _, cs := range cells.WrapMarked(all, ln.mark, room) {
		r := span{end, end}
		if cs = cells.SkipRep(cs); len(cs) > 0 {
			c := cs[len(cs)-1]
			r = span{cs[0].Off, c.Off + c.N}
		}
		l.rows = append(l.rows, r)
		end = r.b
	}
	if v.cache.lines == nil {
		v.cache.lines = map[place]*wrapped{}
	}
	v.cache.lines[p] = l
	return l
}

// lineCells appends the cells of the bytes [a, b) of l's text to dst. a and b
// are at the edges of graphemes.
func lineCells(dst []cells.Cell, l ntconsole.Line, a, b int) []cells.Cell {
	off := 0
	for _, sp := range l {
		s, e := max(a-off, 0), min(b-off, len(sp.Text))
		if s < e {
			dst = cells.Append(dst, sp.Text[s:e], off+s, uint8(sp.Role))
		}
		off += len(sp.Text)
	}
	return dst
}

// count is how many rows the line at p, which is shown, takes.
func (v view) count(p place) int {
	if p.line < 0 {
		return 1
	}
	return len(v.wrap(p).rows)
}

// row is the i-th row of the line at p, which is shown.
func (v view) row(p place, i int) row {
	if p.line < 0 {
		b := v.feed.at(p.block)
		r := row{at: p, last: true}
		switch p.line {
		case lineShared:
			r.cells, r.b = v.sharedCells(b.run)
		case lineTitle:
			r.cells, r.b = v.titleCells(b)
		case lineLost:
			r.cells = v.lostCells(b)
		}
		return r
	}
	l, ln, in := v.wrap(p), v.line(p), v.inset(p)
	s := l.rows[i]
	cs := make([]cells.Cell, 0, in+l.mark+s.b-s.a)
	cs = rep(append(cs, cells.Spaces(in)...))
	room := v.w - in
	if l.mark > 0 {
		mark := lineCells(nil, ln.line, 0, l.mark)
		room -= cells.Width(mark)
		if i > 0 {
			cs = append(cs, rep(mark)...)
		}
	}
	n := len(cs)
	cs = lineCells(cs, ln.line, s.a, s.b)
	keep := cs[:n]
	for _, c := range cs[n:] {
		if c.W <= room || c.Off < l.mark { // the wrapping dropped the others too
			keep = append(keep, c)
		}
	}
	return row{at: p, a: s.a, b: s.b, last: i == len(l.rows)-1, cells: keep}
}

// rep marks cs as not part of a line's text.
func rep(cs []cells.Cell) []cells.Cell {
	for i := range cs {
		cs[i].Rep = true
	}
	return cs
}

// text is what a copy of the line at p, which is shown, holds.
func (v view) text(p place) string {
	switch p.line {
	case lineShared:
		r := v.feed.at(p.block).run
		return titleText(r.title(0), "", r.note())
	case lineTitle:
		b := v.feed.at(p.block)
		return titleText(b.info.Title, b.info.About, b.info.Note)
	case lineLost:
		return ""
	}
	return v.line(p).line.Text()
}

// aboutGap is between a title and what the block is about, and noteGap is the
// fewest cells before a note, and the spaces before it in a copy.
const (
	aboutGap = " · "
	noteGap  = 2
)

func titleText(title, about, note string) string {
	if about != "" {
		title += aboutGap + about
	}
	if note != "" {
		title += "  " + note
	}
	return title
}

// titleCells is the title's row of b, and the length of its text.
func (v view) titleCells(b *Block) ([]cells.Cell, int) {
	fold := ' '
	if len(b.text) > 0 {
		fold = foldMark(v.open(b))
	}
	return v.titleRow(fold, b.info.State, b.info.Title, b.info.About, len(b.info.Title), b.info.Note)
}

// sharedCells is the row a run shares, and the length of its text.
func (v view) sharedCells(r *run) ([]cells.Cell, int) {
	// Each title after the first takes two cells or more, with its comma, so
	// these are more than the row has room for.
	some := r.title(v.w/2 + 2)
	return v.titleRow(foldMark(r.open), r.state(), some, "", titlesLen(r.titles), r.note())
}

func foldMark(open bool) rune {
	if open {
		return '▾'
	}
	return '▸'
}

// titleRow lays out one row: the marks, the title and what the block is about,
// and the note at the right end. What does not fit beside the note is cut
// first, from its end, but to no less than half the room, and then the note. What
// is cut ends with "…", and a note of which nothing would show is left out.
// titleLen is the length of the whole title, of which title may be only the
// start.
func (v view) titleRow(fold rune, state State, title, about string, titleLen int, note string) (cs []cells.Cell, textLen int) {
	const muted = uint8(ntconsole.RoleMuted)
	blank := cells.Cell{G: " ", W: 1, Rep: true}
	cs = make([]cells.Cell, 0, max(4, v.w))
	cs = append(cs, cells.Cell{G: string(fold), W: 1, Rep: true, Role: muted}, blank)
	switch state {
	case Running:
		cs = append(cs, cells.Cell{G: "…", W: 1, Rep: true, Role: uint8(ntconsole.RoleAccent)}, blank)
	case Done:
		cs = append(cs, cells.Cell{G: "✓", W: 1, Rep: true, Role: muted}, blank)
	case Failed:
		cs = append(cs, cells.Cell{G: "✗", W: 1, Rep: true, Role: uint8(ntconsole.RoleError)}, blank)
	case Skipped:
		cs = append(cs, cells.Cell{G: "–", W: 1, Rep: true, Role: muted}, blank)
	}
	parts, headLen := [...]string{title, "", ""}, titleLen
	if about != "" {
		parts[1], parts[2] = aboutGap, about
		headLen += len(aboutGap) + len(about)
	}
	textLen = headLen
	if note != "" {
		textLen += noteGap + len(note)
	}
	room := v.w - len(cs)
	if room <= 0 {
		return cells.Truncate(cs, v.w), textLen
	}
	head, all, off := make([]cells.Cell, 0, room), true, 0
	for _, part := range parts { // each by itself, as they may be of any length
		if all {
			head, all = cells.Fit(head, part, off, uint8(ntconsole.RoleNormal), room-cells.Width(head))
			off += len(part)
		}
	}
	kept, more := cut(head, all, room)
	var end []cells.Cell // what shows of the note
	endMore := 0
	if note != "" {
		nc, whole := cells.Fit(make([]cells.Cell, 0, min(room, len(note))), note, headLen+noteGap, muted, room)
		beside, m := cut(head, all, max(room-noteGap-cells.Width(nc), (room+1)/2))
		if nc, n := cut(nc, whole, room-cells.Width(beside)-m-noteGap); cells.Width(nc) > 0 {
			kept, more, end, endMore = beside, m, nc, n
		}
	}
	// add puts kept in the row, which begins at byte from of the text. With more
	// a "…" follows, which stands for all that is missing up to byte to, for a
	// mouse and a copy too.
	add := func(kept []cells.Cell, more, from, to int) {
		cs = append(cs, kept...)
		if more > 0 {
			if n := len(kept); n > 0 {
				from = kept[n-1].Off + kept[n-1].N
			}
			cs = append(cs, cells.Cell{G: "…", W: 1, Off: from, N: to - from, Role: muted})
		}
	}
	add(kept, more, 0, headLen)
	if end != nil {
		for range room - cells.Width(kept) - more - cells.Width(end) - endMore {
			cs = append(cs, blank)
		}
		add(end, endMore, headLen+noteGap, textLen)
	}
	return cs, textLen
}

// cut returns as much of cs as shows in w cells, and 1 if there is more, which
// takes a cell then. all says whether cs is all there is.
func cut(cs []cells.Cell, all bool, w int) (kept []cells.Cell, more int) {
	if all && cells.Width(cs) <= w {
		return cs, 0
	}
	return cells.Truncate(cs, w-1), 1
}

// lostCells is the row that says how many lines of b the limit has taken.
func (v view) lostCells(b *Block) []cells.Cell {
	text := " earlier lines are gone"
	if b.lost == 1 {
		text = " earlier line is gone"
	}
	cs := rep(cells.Append(cells.Spaces(indent), thousands(b.lost)+text, 0, uint8(ntconsole.RoleMuted)))
	return cells.Truncate(cs, v.w)
}

// thousands writes n with a comma every three digits.
func thousands(n int) string {
	s := strconv.Itoa(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

// above returns the n rows that end with the i-th of the line at p, the oldest
// first, or fewer when there are no more.
func (v view) above(p place, i, n int) []row {
	out := make([]row, 0, max(0, n))
	for ok := true; ok && len(out) < n; {
		for ; i >= 0 && len(out) < n; i-- {
			out = append(out, v.row(p, i))
		}
		if p, ok = v.prev(p); ok {
			i = v.count(p) - 1
		}
	}
	slices.Reverse(out)
	return out
}
