// Copyright (c) 2026 Neomantra Corp.

package blocks

import (
	"math"
	"strings"
	"time"
	"unicode/utf8"

	"nimbleterminal.dev/ntconsole"
	"nimbleterminal.dev/ntconsole/internal/cells"
)

const (
	// multiClickTime is how soon a press on the same cell counts as the next
	// click of a double or triple click, as in the Model.
	multiClickTime = 500 * time.Millisecond
	// wheelStep is the rows a turn of the wheel scrolls.
	wheelStep = 3
)

// part is the bytes [a, b) of what a copy of the line at a place holds: the
// grapheme, word or line a press or a drag landed on. a and b are the same
// where there is no text, as past the end of a row.
type part struct {
	at   place
	a, b int
}

// selection is what is selected, from the earlier of the anchor's and the
// head's starts to the later of their ends. It names text and not rows, so it
// survives scrolling, resizing and new output.
type selection struct {
	on       bool // there is a selection: it is drawn and can be copied
	dragging bool // the button went down on a row and is not up yet
	edge     int  // the last drag was above (-1) or below (+1) the rows, else 0
	anchor   part
	head     part

	// The last press, to count double and triple clicks.
	lastAt       time.Time
	lastX, lastY int
	clicks       int
	spent        bool  // it was a click on a title or the marker: quick ones after it do nothing
	title        place // the title or shared row it was on, if titled
	titled       bool
}

// hitWhere is where a cell of the console's area is.
type hitWhere uint8

const (
	hitOutside    hitWhere = iota // not in the area
	hitEmpty                      // in the area, with no rows shown
	hitRow                        // on a row
	hitBlank                      // on a blank row above them
	hitUnfinished                 // on a line of the log that is still being written
	hitMore                       // on the "more below" marker
	hitAbove                      // above the rows (the frame's top edge)
	hitBelow                      // below them: the list or prompt rows, the bottom edge
)

// drawnAs returns what s, a Screen this Console returned, shows: one of the
// last few, else the newest.
func (c *Console) drawnAs(s ntconsole.Screen) *drawn {
	for i := range c.frames {
		d := c.frames[(c.frame-i+len(c.frames))%len(c.frames)]
		if d != nil && d.s.Following == s.Following && same(d.s.Log, s.Log) && same(d.s.Question, s.Question) {
			return d
		}
	}
	if d := c.frames[c.frame]; d != nil {
		return d
	}
	return &drawn{s: s}
}

// same reports whether a and b are one slice, and not only equal.
func same(a, b []ntconsole.Line) bool {
	return len(a) == len(b) && (len(a) == 0 || &a[0] == &b[0])
}

// hit maps cell (x, y) of s, drawn in w×h cells in frame f, to a part of the
// row there. Above the rows it is the start of the topmost, below them and on
// an unfinished line the end of the lowest, and past a row's text its end. y may
// be outside the area.
func (c *Console) hit(s ntconsole.Screen, w, h int, f *ntconsole.Frame, x, y int) (part, hitWhere) {
	iw, ih := f.Inner(w, h)
	if iw != w || ih != h {
		x, y = x-1, y-1
	}
	d := c.drawnAs(s)
	room := roomIn(d.s, iw, ih)
	if !d.s.Following && room > 0 {
		room--
		if y == room && x >= 0 && x < iw {
			return part{}, hitMore
		}
	}
	rows := d.rows
	if len(rows) > room {
		rows = rows[len(rows)-max(0, room):]
	}
	top := room - len(rows)
	pending := false // the pointer is on a line that cannot be selected yet
	for len(rows) > 0 && rows[len(rows)-1].at.block == pendingBlock {
		rows = rows[:len(rows)-1]
		pending = pending || y == top+len(rows)
	}
	if len(rows) == 0 {
		return part{}, hitEmpty
	}
	switch bottom := top + len(rows) - 1; {
	case y < 0:
		return rows[0].start(), hitAbove
	case pending:
		return rows[len(rows)-1].end(), hitUnfinished
	case y > bottom:
		return rows[len(rows)-1].end(), hitBelow
	case y < top:
		return rows[0].start(), hitBlank
	}
	return rows[y-top].part(x), hitRow
}

// start is the empty part where the row's text begins. The row of lines that
// are lost has none: the line after it stands in.
func (r row) start() part { return part{r.at, r.a, r.a} }

// end is the empty part where the row's text ends, and all that was cut from a
// title with it.
func (r row) end() part { return part{r.at, r.b, r.b} }

// part is the grapheme in the x-th cell of the row. A mark or an indent is
// where the text begins, and the gap before a note is where the title ends,
// what was cut from it included.
func (r row) part(x int) part {
	if x < 0 {
		return r.start()
	}
	at, inText := 0, false
	for i, c := range r.cells {
		inText = inText || !c.Rep
		if x >= at+c.W {
			at += c.W
			continue
		}
		if !c.Rep {
			return part{r.at, c.Off, c.Off + c.N}
		}
		if inText {
			for _, n := range r.cells[i:] {
				if !n.Rep {
					return part{r.at, n.Off - noteGap, n.Off - noteGap}
				}
			}
		}
		return r.start()
	}
	return r.end()
}

// point is a place in the text shown: a byte of the line at a place.
type point struct {
	at  place
	off int
}

func (p point) less(q point) bool { return p.at.less(q.at) || p.at == q.at && p.off < q.off }

// ends is where the two ends of p are now. One that was dropped by the limit
// is at the start of the oldest text there is, and gone. One that is hidden is
// after the title that hides it if a selection starts there, and at the end of
// that title if it ends there. ok is false for one whose text was replaced.
func (v view) ends(p part) (a, b point, gone, ok bool) {
	blk := v.feed.at(p.at.block)
	if blk == nil {
		q, ok := v.first()
		return point{q, 0}, point{q, 0}, true, ok
	}
	if p.at.line == lineLost {
		p = part{place{blk.id, blk.base}, 0, 0} // it has no text: the next line begins
	}
	if p.at.line >= 0 {
		if p.at.line < blk.fresh {
			return a, b, false, false
		}
		if p.at.line < blk.base {
			p, gone = part{place{blk.id, blk.base}, 0, 0}, true
		}
	}
	q, ok := v.resolve(p.at)
	if !ok {
		return a, b, false, false
	}
	text := v.text(q)
	if q != p.at {
		b = point{q, len(text)}
		n, ok := v.next(q)
		if !ok {
			n = place{pendingBlock, math.MaxInt} // after all that is shown
		}
		return point{n, 0}, b, gone, true
	}
	return point{q, snap(text, p.a)}, point{q, snap(text, p.b)}, gone, true
}

// snap is off, or the nearest place before it where a character of text
// begins: a title may have changed under it.
func snap(text string, off int) int {
	if off >= len(text) {
		return len(text)
	}
	for off > 0 && !utf8.RuneStart(text[off]) {
		off--
	}
	return off
}

// selected is where the selection starts and ends in what is shown. When it
// has nothing left it ends, and ok is false.
func (c *Console) selected(v view) (start, end point, ok bool) {
	if !c.sel.on {
		return start, end, false
	}
	start, end, gone, ok1 := v.ends(c.sel.anchor)
	a, b, gone2, ok2 := v.ends(c.sel.head)
	if a.less(start) {
		start = a
	}
	if end.less(b) {
		end = b
	}
	if !ok1 || !ok2 || gone && gone2 || end.less(start) {
		c.sel.on = false
		return start, end, false
	}
	return start, end, true
}

// markSelected draws the selected cells of rows as selected, and the gap
// between a title and its note when both are.
func markSelected(rows []row, start, end point) {
	const role = uint8(ntconsole.RoleSelection)
	for _, r := range rows {
		if r.at.less(start.at) || end.at.less(r.at) {
			continue
		}
		last := -1 // the last selected cell
		for i, c := range r.cells {
			if c.Rep || (point{r.at, c.Off}).less(start) || end.less(point{r.at, c.Off + c.N}) {
				continue
			}
			for j := i; j >= 0 && (j == i || last >= 0 && j > last && r.cells[j].Rep); j-- {
				r.cells[j].Role = role
			}
			last = i
		}
	}
}

// Mouse applies one pointer event to the console drawn as s in w×h cells in
// frame f, as [ntconsole.Model.Mouse] does, and reports whether it was used.
//
// A click on a title, or on the row that several share, opens or closes what
// is under it, if there is anything, and more clicks there in quick succession
// do nothing. A click on the "more below" marker goes to the newest. A drag, a
// double and a triple click select text, titles included, and the wheel
// scrolls, a question that does not fit before the blocks. Any press ends
// browsing.
func (c *Console) Mouse(ev ntconsole.Mouse, s ntconsole.Screen, w, h int, f *ntconsole.Frame) bool {
	if ev.Time.IsZero() {
		ev.Time = time.Now()
	}
	inside := ev.X >= 0 && ev.Y >= 0 && ev.X < w && ev.Y < h
	switch ev.Action {
	case ntconsole.MouseWheelUp, ntconsole.MouseWheelDown:
		if !inside {
			return false
		}
		if _, scrolls := c.Popup(); scrolls {
			return c.Model.Mouse(ev, s, w, h, f)
		}
		delta := wheelStep
		if ev.Action == ntconsole.MouseWheelUp {
			delta = -wheelStep
		}
		c.scroll(s, delta)
		return true
	case ntconsole.MousePress:
		if !inside {
			return false
		}
		c.press(ev, s, w, h, f)
		return true
	case ntconsole.MouseDrag:
		if !c.sel.dragging {
			return false
		}
		if w > 0 && h > 0 {
			c.drag(ev, s, w, h, f)
		}
		return true
	case ntconsole.MouseRelease:
		if !c.sel.dragging {
			return false
		}
		c.sel.dragging, c.sel.edge = false, 0
		if c.sel.on {
			if text, ok := c.Selection(); ok && c.CopyOnRelease {
				c.copyText(text)
			}
		} else if c.sel.titled {
			c.toggle(c.sel.title)
		}
		return true
	}
	return false
}

// scroll scrolls delta rows, for a pointer over s.
func (c *Console) scroll(s ntconsole.Screen, delta int) {
	if !c.sized() {
		return
	}
	room := roomIn(s, c.w, c.h)
	v := c.begin()
	defer c.Feed.mu.Unlock()
	c.scrollBy(v, room, delta)
	c.mark.first, c.mark.some = false, false // it may go out of view
}

func (c *Console) press(ev ntconsole.Mouse, s ntconsole.Screen, w, h int, f *ntconsole.Frame) {
	sel := &c.sel
	p, where := c.hit(s, w, h, f, ev.X, ev.Y)
	c.mark = mark{}
	since := ev.Time.Sub(sel.lastAt)
	quick := sel.clicks > 0 && ev.X == sel.lastX && ev.Y == sel.lastY && since >= 0 && since <= multiClickTime
	sel.lastAt, sel.lastX, sel.lastY = ev.Time, ev.X, ev.Y
	sel.on, sel.dragging, sel.edge, sel.titled = false, false, 0, false
	if quick && sel.spent {
		return // whatever has moved under the pointer
	}
	sel.spent = false
	if quick && sel.clicks < 3 {
		sel.clicks++
	} else {
		sel.clicks = 1
	}
	switch where {
	case hitMore:
		sel.spent = true
		c.pos = position{}
		return
	case hitRow, hitBlank, hitUnfinished:
	default:
		return
	}
	sel.dragging = true
	switch {
	case sel.clicks == 1:
		if where == hitRow && (p.at.line == lineTitle || p.at.line == lineShared) {
			sel.title, sel.titled, sel.spent = p.at, true, true
		}
	case where == hitUnfinished: // it cannot be selected yet
	default:
		p = c.widen(p, sel.clicks == 3)
		sel.on = sel.clicks == 3 || p.a < p.b
	}
	sel.anchor, sel.head = p, p
}

// widen is the word that p is in, or its whole line.
func (c *Console) widen(p part, line bool) part {
	v := c.begin()
	defer c.Feed.mu.Unlock()
	if q, ok := v.resolve(p.at); !ok || q != p.at {
		return p
	}
	text := v.text(p.at)
	switch {
	case line:
		p.a, p.b = 0, len(text)
	case p.a < len(text):
		p.a, p.b = cells.Word(text, p.a)
	}
	return p
}

func (c *Console) drag(ev ntconsole.Mouse, s ntconsole.Screen, w, h int, f *ntconsole.Frame) {
	sel := &c.sel
	p, where := c.hit(s, w, h, f, min(max(ev.X, 0), w-1), ev.Y)
	sel.edge = 0
	switch where {
	case hitEmpty:
		return
	case hitMore:
		// The marker is below the rows.
		rows := c.drawnAs(s).rows
		if len(rows) == 0 {
			return
		}
		p, sel.edge = rows[len(rows)-1].end(), 1
	case hitAbove:
		sel.edge = -1
	case hitBelow:
		sel.edge = 1
	}
	if sel.edge != 0 {
		c.scroll(s, sel.edge)
	}
	if p != sel.anchor {
		sel.on, sel.titled = true, false // no click, whatever becomes of the selection
	}
	sel.head = p
}

// selectLines selects whole lines, from one that is shown to another, in
// either order. The caller holds Feed.mu.
func (c *Console) selectLines(v view, from, to place) {
	c.sel.on, c.sel.dragging, c.sel.edge = true, false, 0
	c.sel.anchor = part{from, 0, len(v.text(from))}
	c.sel.head = part{to, 0, len(v.text(to))}
}

// copyText asks the program to put text on the clipboard: TakeCopy hands it
// over.
func (c *Console) copyText(text string) { c.Ctx().Copy(text) }

// HasSelection reports whether text is selected. A selection whose text is all
// gone, dropped, replaced or cleared, ends.
func (c *Console) HasSelection() bool {
	if !c.sel.on {
		return false
	}
	v := c.begin()
	defer c.Feed.mu.Unlock()
	_, _, ok := c.selected(v)
	return ok
}

// ClearSelection drops the selection, and ends a drag going on.
func (c *Console) ClearSelection() {
	c.sel.on, c.sel.dragging, c.sel.edge = false, false, 0
}

// DragPastEdge reports whether a selection drag is going on with its last
// event above or below the rows, as [ntconsole.Model.DragPastEdge] does.
func (c *Console) DragPastEdge() bool { return c.sel.dragging && c.sel.edge != 0 }

// Selection returns the selected text: the selected part of each line, its
// trailing spaces trimmed, joined by newlines. A wrapped line is one line. A
// title is followed by what its row has after it: " · " and [Info].About, two
// spaces and the note. The marks, the indent and the text of closed blocks are
// not in it. What a row has no room for is behind its "…", and is selected with
// that. ok is false when nothing is selected, or only blanks.
func (c *Console) Selection() (text string, ok bool) {
	if !c.sel.on {
		return "", false
	}
	v := c.begin()
	defer c.Feed.mu.Unlock()
	start, end, ok := c.selected(v)
	if !ok {
		return "", false
	}
	var b strings.Builder
	for p, more := start.at, true; more && !end.at.less(p); p, more = v.next(p) {
		if p.line == lineLost {
			continue
		}
		t := v.text(p)
		lo, hi := 0, len(t)
		if p == end.at {
			hi = min(end.off, hi)
		}
		if p == start.at {
			lo = min(start.off, hi)
		} else {
			b.WriteByte('\n')
		}
		b.WriteString(strings.TrimRight(t[lo:hi], " "))
	}
	text = strings.TrimRight(b.String(), "\n")
	return text, strings.TrimSpace(text) != ""
}
