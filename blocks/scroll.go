// Copyright (c) 2026 Neomantra Corp.

package blocks

import "nimbleterminal.dev/ntconsole"

// Scrolling is by rows, and as in the plain console: following, the newest row
// is on the lowest row there is for blocks; scrolled back, the "more below"
// marker takes that one, and the view holds still while output arrives. A
// block can also grow, open or close in the middle of the view: what is above
// it stays where it is.

// rowAt is one row of what is shown: the i-th of the line at p.
type rowAt struct {
	p place
	i int
}

func (r rowAt) less(q rowAt) bool { return r.p.less(q.p) || r.p == q.p && r.i < q.i }

// anchor is a row that a view is held by, from one operation to the next.
type anchor struct {
	rowAt
	from int // the number that its block's text began with, to find the line again when all of it is replaced
}

func (v view) anchor(r rowAt) anchor {
	if b := v.feed.at(r.p.block); b != nil {
		return anchor{r, b.base}
	}
	return anchor{rowAt: r}
}

// position is where a view is scrolled to: the last row it shows, or the
// newest while back is false. A line has other rows at another width, where
// the row is found again by what it shows.
//
// While the width, the room and the level of detail stay as they were, it is
// the first row that stays, and the last one follows from it.
type position struct {
	back bool
	at   anchor
	w    int  // the width that at.i is for
	off  int  // the byte the row begins with
	end  bool // it was the line's last row

	top    anchor
	room   int // 0 when the first row is not known: following, before a frame is drawn
	detail Detail
	opens  int // Feed.opens at the last frame drawn while following
}

// scrollAll is a distance past either end of what is shown.
const scrollAll = 1 << 30

// scrollKey is how far a scrolling key moves the view when a page is page
// rows, back when negative, as in the Model. ok is false for any other key.
func scrollKey(k ntconsole.Key, page int) (delta int, ok bool) {
	switch {
	case k.Paste:
		return 0, false
	case k.Mod == 0 && k.Code == ntconsole.KeyPgUp:
		return -page, true
	case k.Mod == 0 && k.Code == ntconsole.KeyPgDown:
		return page, true
	case k.Mod == ntconsole.ModShift && k.Code == ntconsole.KeyUp:
		return -1, true
	case k.Mod == ntconsole.ModShift && k.Code == ntconsole.KeyDown:
		return 1, true
	case k.Mod == ntconsole.ModCtrl && k.Code == ntconsole.KeyHome:
		return -scrollAll, true
	case k.Mod == ntconsole.ModCtrl && k.Code == ntconsole.KeyEnd:
		return scrollAll, true
	}
	return 0, false
}

// scrollKeys handles a scrolling key and reports whether k is one. While
// typing the Model has it too: it closes a list or ends a search, as any key
// does. Its log is not drawn, and is made to follow again.
func (c *Console) scrollKeys(k ntconsole.Key) bool {
	if _, ok := scrollKey(k, 1); !ok {
		return false
	}
	if !c.mark.on {
		c.pass(k)
		c.Log.Scroll(ntconsole.Key{Code: ntconsole.KeyEnd, Mod: ntconsole.ModCtrl}, 1)
	}
	if !c.sized() {
		return true
	}
	room := c.roomNow()
	v := c.begin()
	defer c.Feed.mu.Unlock()
	delta, _ := scrollKey(k, page(room))
	c.scrollBy(v, room, delta)
	c.mark.first, c.mark.some = false, false // it may go out of view
	return true
}

// page is the rows of blocks shown while scrolled back, of room rows that the
// marker takes one of. It is at least one.
func page(room int) int { return max(1, room-1) }

// roomNow is room for the prompt as it is, or as it will be once the command
// that is running has ended: a menu it was entered from is still open now. It
// does not count as showing a question. The feed must not be locked.
func (c *Console) roomNow() int {
	c.Feed.mu.Lock()
	c.notice()
	c.Feed.mu.Unlock()
	if _, asking := c.Asking(); !asking && (c.mark.on || c.entered && !c.asked) { // browsing hides a menu
		return c.h - 1
	}
	rows, _ := c.Popup()
	return max(0, c.h-1-rows)
}

// lastRow is the last row shown; ok is false when nothing is.
func (v view) lastRow() (r rowAt, ok bool) {
	p, ok := v.last()
	if !ok {
		return rowAt{}, false
	}
	return rowAt{p, v.count(p) - 1}, true
}

// move is the row delta rows after r, before it when negative, and by how many
// rows it stopped short, at the first or the last.
func (v view) move(r rowAt, delta int) (q rowAt, short int) {
	for delta < 0 {
		n := min(r.i, -delta)
		r.i -= n
		if delta += n; delta == 0 {
			break
		}
		p, ok := v.prev(r.p)
		if !ok {
			return r, -delta
		}
		r = rowAt{p, v.count(p) - 1}
		delta++
	}
	for delta > 0 {
		n := min(v.count(r.p)-1-r.i, delta)
		r.i += n
		if delta -= n; delta == 0 {
			break
		}
		p, ok := v.next(r.p)
		if !ok {
			return r, delta
		}
		r = rowAt{p, 0}
		delta--
	}
	return r, 0
}

// fill is r, the last row of a view of n rows, moved down as far as it takes
// to leave none of them blank.
func (v view) fill(r rowAt, n int) rowAt {
	if _, short := v.move(r, -(n - 1)); short == 0 {
		return r
	}
	p, _ := v.first()
	r, _ = v.move(rowAt{p, 0}, n-1)
	return r
}

// find is the row that a scrolled view shows last. ok is false when nothing is
// shown.
func (v view) find(pos position) (r rowAt, ok bool) {
	p, ok := v.resolve(pos.at.p)
	if !ok {
		return rowAt{}, false
	}
	last := v.count(p) - 1
	switch {
	case p != pos.at.p, pos.w != v.w && pos.end:
		return rowAt{p, last}, true
	case pos.w == v.w:
		return rowAt{p, min(pos.at.i, last)}, true
	}
	i := last
	for rows := v.wrap(p).rows; i > 0 && rows[i].a > pos.off; {
		i--
	}
	return rowAt{p, i}, true
}

// stays reports whether the row the view began with is still shown, in a view
// of the same size and level of detail.
func (p position) stays(v view, room int) bool {
	q, ok := v.resolve(p.top.p)
	return ok && q == p.top.p && p.room == room && p.w == v.w && p.detail == v.detail
}

// lowest is the last row of a view scrolled back. ok is false when nothing is
// shown.
func (c *Console) lowest(v view, room int) (r rowAt, ok bool) {
	if !c.pos.stays(v, room) {
		return v.find(c.pos)
	}
	top := c.pos.top.rowAt
	top.i = min(top.i, v.count(top.p)-1)
	r, _ = v.move(top, page(room)-1)
	return r, true
}

// hold stops following when the Info of a block has opened it while the user
// browses: that does not move the view.
func (c *Console) hold(v view) {
	if !c.mark.on || c.pos.back || c.pos.opens == v.feed.opens || !c.pos.stays(v, c.pos.room) {
		return
	}
	r, _ := c.lowest(v, c.pos.room)
	c.settle(v, v.fill(r, page(c.pos.room)), c.pos.room)
}

// settle scrolls to r, the last row of a view scrolled back, or follows when
// that shows as much.
func (c *Console) settle(v view, r rowAt, room int) {
	last, _ := v.lastRow()
	if q, _ := v.move(r, 1); q == last {
		c.pos = position{}
		return
	}
	top, _ := v.move(r, -(page(room) - 1))
	c.pos = position{back: true, at: v.anchor(r), w: v.w, end: r.i == v.count(r.p)-1, top: v.anchor(top), room: room, detail: v.detail}
	if r.p.line >= 0 {
		c.pos.off = v.wrap(r.p).rows[r.i].a
	}
}

// fit brings a scrolled view up to date with what is shown now, and keeps it
// full.
func (c *Console) fit(v view, room int) {
	if !c.pos.back {
		return
	}
	was := c.pos
	r, ok := c.lowest(v, room)
	if !ok {
		c.pos = position{}
		return
	}
	r = v.fill(r, page(room))
	c.settle(v, r, room)
	if q, _ := v.find(was); c.pos.back && q == r && r.p == was.at.p {
		// The same row, though it may be another now that the width is. What
		// it was scrolled to stays what to look for, or changing the width
		// back and forth would move the view a little each time.
		c.pos.off = was.off
		c.pos.end = was.end && (c.pos.end || was.w != v.w)
	}
}

// scrollBy scrolls delta rows, back when negative, in room rows. It stops at
// the oldest page, and follows again at the newest.
func (c *Console) scrollBy(v view, room, delta int) {
	c.mark.home = nil
	r, ok := v.lastRow()
	if !ok || delta >= scrollAll || delta > 0 && !c.pos.back {
		c.pos = position{}
		return
	}
	switch {
	case delta <= -scrollAll: // the oldest page: no need to go through the rest
		p, _ := v.first()
		r = rowAt{p, 0}
	case c.pos.back:
		r, _ = c.lowest(v, room)
		r, _ = v.move(r, delta)
	default:
		// Following shows as many rows as a view scrolled to one row above
		// the last one, and the marker.
		r, _ = v.move(r, delta-1)
	}
	c.settle(v, v.fill(r, page(room)), room)
}

// window is the first and the last row in view, and how many fit there. ok is
// false when nothing is shown.
func (c *Console) window(v view, room int) (top, bottom rowAt, n int, ok bool) {
	n = max(1, room)
	if bottom, ok = v.lastRow(); !ok {
		return top, bottom, n, false
	}
	if c.pos.back {
		n = page(room)
		bottom, _ = c.lowest(v, room)
	}
	top, _ = v.move(bottom, -(n - 1))
	return top, bottom, n, true
}

// distance is the rows from one row down to another, or limit if that is less.
func (v view) distance(from, to rowAt, limit int) int {
	d := 0
	for from.p != to.p && d < limit {
		d += v.count(from.p) - from.i
		p, ok := v.next(from.p)
		if !ok {
			return limit
		}
		from = rowAt{p, 0}
	}
	return min(d+to.i-from.i, limit)
}

// under reports whether q is p, a title or a shared row, or one of the lines
// that p opens and closes.
func (v view) under(p, q place) bool {
	if p.line == lineShared {
		return q.block >= p.block && q.block < p.block+v.feed.at(p.block).run.n
	}
	return q.block == p.block
}

// height is the rows of p, a title or a shared row, and of what is open under
// it, or limit if that is less.
func (v view) height(p place, limit int) int {
	d := 1
	for q, ok := v.next(p); ok && d < limit && v.under(p, q); q, ok = v.next(q) {
		d += v.count(q)
	}
	return min(d, limit)
}

// align scrolls so that at is r rows below the top of the view, or higher if
// the n rows from it on would not fit: they all show, or as many as there is
// room for.
func (c *Console) align(v view, at rowAt, r, n, room int) {
	c.mark.home = nil
	bottom := func(size int) rowAt {
		top := r
		if top+n > size {
			top = max(0, size-n)
		}
		b, _ := v.move(at, size-1-top)
		return b
	}
	last, _ := v.lastRow()
	if bottom(max(1, room)) == last {
		c.pos = position{}
		return
	}
	c.settle(v, v.fill(bottom(page(room)), page(room)), room)
}

// SetOpen opens or closes a block, as by hand: that beats the level of detail
// until another level is chosen. One that is opened is scrolled into view, and
// opens the row it shares in Summary. It does nothing to a block without a
// title.
func (c *Console) SetOpen(b *Block, open bool) {
	if b == nil || b.feed != c.Feed {
		return
	}
	c.fold(b, false, open)
}

// toggle opens or closes what is under p, a title or a shared row. It does
// nothing if p is not shown any more, or has no text under it: the user would
// not see that the block is open or closed by hand from then on.
func (c *Console) toggle(p place) {
	v := c.begin()
	b := v.feed.at(p.block)
	q, _ := v.resolve(p)
	open := b != nil && (p.line == lineShared && !b.run.open || p.line == lineTitle && !v.open(b))
	empty := b != nil && p.line == lineTitle && len(b.text) == 0
	c.Feed.mu.Unlock()
	if b != nil && q == p && !empty {
		c.fold(b, p.line == lineShared, open)
	}
}

// fold opens or closes b, or with shared set the shared row of the run that b
// begins.
func (c *Console) fold(b *Block, shared, open bool) {
	room := 0
	if c.sized() {
		room = c.roomNow()
	}
	v := c.begin()
	defer c.Log.Wake()
	defer c.Feed.mu.Unlock()
	if b.gone || !b.titled {
		return
	}
	set := func() {
		switch {
		case shared:
			b.run.open = open
			return
		case open:
			b.hand = 1
		default:
			b.hand = -1
		}
		if open || b.run.n == 1 {
			b.run.open = open
		}
	}
	p := place{b.id, lineTitle}
	if shared {
		p.line = lineShared
	}
	if !c.sized() {
		set()
		return
	}

	// The rows above the title, or above the shared row it is still under, do
	// not change, so what counts is how far below the top of the view it is.
	before, _ := v.resolve(p)
	top, bottom, n, _ := c.window(v, room)
	first := rowAt{before, 0}
	above, below := first.less(top), bottom.less(first)
	inside := above && v.under(before, top.p) // the view begins under the title
	r := 0
	if !above && !below {
		r = v.distance(top, first, n)
	}
	set()
	switch {
	case open:
		if below {
			r = n
		}
		r += v.distance(first, rowAt{p, 0}, n+1)
		c.align(v, rowAt{p, 0}, r, v.height(p, n+1), room)
	case !above && !below || inside:
		c.align(v, first, r, 1, room)
	}
}
