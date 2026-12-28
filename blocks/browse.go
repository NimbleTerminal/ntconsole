// Copyright (c) 2026 Neomantra Corp.

package blocks

import (
	"math"
	"strings"

	"nimbleterminal.dev/ntconsole"
	"nimbleterminal.dev/ntconsole/internal/cells"
)

// mark is what browsing has marked.
type mark struct {
	on   bool  // browsing: the keys move the mark, and the prompt is hidden
	kept bool  // typing again: a block stays marked until a line entered has run
	at   place // a block's lineTitle, also for plain text; a lineShared; or a line of a block's text
	run  *run  // of a shared row, which outlives the block that names it

	// What was in view in the last frame: its first row, or some of it. That
	// is kept in view, until the user scrolls.
	first, some bool

	// home is where the view was before it was scrolled from the middle of a
	// block's text to the block's title, or nil. It goes back there with the
	// mark, unless something else has scrolled it or been marked.
	home *position
}

// goHome scrolls back to where the view was in the text of the marked block.
func (c *Console) goHome() {
	if h := c.mark.home; h != nil {
		c.pos, c.mark.home = *h, nil
	}
}

// findMark brings the mark up to date with what is shown, and reports whether
// there is one. It ends when its block leaves the feed. The caller holds
// Feed.mu.
func (c *Console) findMark(v view) bool {
	m := &c.mark
	if !m.on && !m.kept {
		return false
	}
	b := v.feed.at(m.at.block)
	if b == nil && m.at.line == lineShared {
		if bs := v.feed.blocks; len(bs) > 0 && bs[0].run == m.run {
			b, m.at.block = bs[0], bs[0].id
		}
	}
	if b == nil {
		*m = mark{}
		return false
	}
	if m.kept {
		return true
	}
	if m.at.line >= 0 {
		if m.at.line >= b.fresh && len(b.text) > 0 && v.open(b) && !v.hidden(b) {
			m.at.line = min(max(m.at.line, b.base), b.base+len(b.text)-1)
			return true
		}
		m.at.line = lineTitle // that line was replaced, or is hidden
	}
	if b.titled {
		m.at, _ = v.resolve(m.at)
		m.run = b.run
	}
	return true
}

// hasMark reports whether blocks are being browsed, or one stays marked.
func (c *Console) hasMark() bool {
	if !c.mark.on && !c.mark.kept {
		return false
	}
	v := c.begin()
	defer c.Feed.mu.Unlock()
	return c.findMark(v)
}

func (c *Console) browsing() bool { return c.hasMark() && c.mark.on }

// stopBrowsing goes back to the prompt. With keep set the block stays marked,
// but a shared row, which stands for several, does not.
func (c *Console) stopBrowsing(keep bool) {
	c.goHome()
	at := c.mark.at
	c.mark = mark{}
	c.ClearSelection()
	if keep && at.line != lineShared {
		c.mark = mark{kept: true, at: place{at.block, lineTitle}}
	}
}

// Browse starts browsing the blocks with the keys, as Keys.Browse does, at the
// newest one in view. It returns false when there is none to mark, and while a
// question shows. A command can call it.
//
// While browsing, the prompt's row shows the keys that work there. Any other
// key goes back to the prompt and is typed, and a search that was open there
// ends. A question ends browsing too, and the block stays marked.
func (c *Console) Browse() bool {
	if _, asking := c.Asking(); asking || !c.sized() {
		return false
	}
	if c.browsing() {
		return true
	}
	room := c.roomNow()
	v := c.begin()
	defer c.Feed.mu.Unlock()
	_, bottom, _, ok := c.window(v, room)
	p := bottom.p
	if ok && p.block == pendingBlock {
		p, ok = v.upTo(len(v.feed.blocks) - 1)
	}
	if !ok {
		return false
	}
	c.ClearSelection()
	c.mark = mark{on: true, at: stop(p)}
	c.findMark(v)
	// The text it is in the middle of is not moved, but a title is shown.
	if first, last, ok := c.markRows(v); ok {
		if top, bottom, _, _ := c.window(v, c.h-1); last.less(top) || bottom.less(first) {
			c.reveal(v, c.h-1, true)
		}
	}
	return true
}

// Marked returns the block that is marked: while browsing, and after going
// back to the prompt by typing until the line entered has run. A program can
// ask it from a command or a reserved key, to do something with that block. A
// command that asks a question first calls it before that and keeps the block,
// which is not marked any more when the answer comes. ok is false when there is
// none, and for a row that several blocks share.
func (c *Console) Marked() (b *Block, ok bool) {
	if !c.mark.on && !c.mark.kept {
		return nil, false
	}
	v := c.begin()
	defer c.Feed.mu.Unlock()
	if !c.findMark(v) || c.mark.at.line == lineShared {
		return nil, false
	}
	return v.feed.at(c.mark.at.block), true
}

// stop is what browsing marks for a line at p that is shown: its block or the
// shared row.
func stop(p place) place {
	if p.line == lineShared {
		return p
	}
	return place{p.block, lineTitle}
}

// nextStop is what browsing marks after at; ok is false after the last.
func (v view) nextStop(at place) (place, bool) {
	b := v.feed.at(at.block)
	i := v.index(b.id) + 1
	if at.line == lineShared {
		if b.run.open {
			return place{b.id, lineTitle}, true
		}
		i = v.index(b.run.first + b.run.n)
	}
	p, ok := v.from(i)
	return stop(p), ok && p.block != pendingBlock
}

// prevStop is what browsing marks before at.
func (v view) prevStop(at place) (place, bool) {
	b := v.feed.at(at.block)
	if at.line == lineTitle && v.grouped(b) && b.id == b.run.first {
		return place{b.id, lineShared}, true
	}
	p, ok := v.upTo(v.index(b.id) - 1)
	return stop(p), ok
}

// markRows is the first and the last row of what is marked, or of the line the
// selection was brought to. ok is false when it has none, as plain text that
// is empty for now.
func (c *Console) markRows(v view) (first, last rowAt, ok bool) {
	p := c.mark.at
	if _, _, on := c.selected(v); on {
		p, _ = v.resolve(c.sel.head.at)
	} else if b := v.feed.at(p.block); p.line == lineTitle && !b.titled {
		if len(b.text) == 0 {
			return first, last, false
		}
		end := place{b.id, b.base + len(b.text) - 1}
		return rowAt{place{b.id, b.base}, 0}, rowAt{end, v.count(end) - 1}, true
	}
	return rowAt{p, 0}, rowAt{p, v.count(p) - 1}, true
}

// reveal scrolls just far enough to show all that is marked, or as much of it
// as there is room for. from says that the user comes from the text of the
// marked block, and may go back there.
func (c *Console) reveal(v view, room int, from bool) {
	first, last, ok := c.markRows(v)
	if !ok {
		return
	}
	top, bottom, n, _ := c.window(v, room)
	size := v.distance(first, last, n) + 1
	switch {
	case first.less(top):
		was := c.pos
		c.align(v, first, 0, size, room)
		if from {
			c.mark.home = &was
		}
	case bottom.less(last) && first != top:
		c.align(v, first, n, size, room)
	}
}

// showMark is reveal, after a key.
func (c *Console) showMark(from bool) {
	v := c.begin()
	defer c.Feed.mu.Unlock()
	if c.findMark(v) && c.mark.on {
		c.reveal(v, c.h-1, from)
	}
}

// holdMark keeps what is marked in view when output, or another size or level
// of detail, would push it out.
func (c *Console) holdMark(v view, room int) {
	if !c.mark.on {
		return
	}
	first, last, ok := c.markRows(v)
	if !ok {
		c.mark.first, c.mark.some = false, false
		return
	}
	top, bottom, n, _ := c.window(v, room)
	switch m := c.mark; {
	case m.first && first.less(top):
		c.align(v, first, 0, 1, room)
	case m.some && last.less(top):
		c.align(v, last, 0, 1, room)
	case m.some && bottom.less(first):
		c.align(v, first, n, 1, room)
	}
	top, bottom, _, _ = c.window(v, room)
	c.mark.first = !first.less(top) && !bottom.less(first)
	c.mark.some = !last.less(top) && !bottom.less(first)
}

// drawMark draws what is marked as a selection is.
func (c *Console) drawMark(v view, rows []row) {
	if !c.mark.on && !c.mark.kept {
		return
	}
	at := c.mark.at
	start, end := point{place{at.block, 0}, 0}, point{place{at.block, math.MaxInt}, 0}
	if b := v.feed.at(at.block); at.line != lineTitle || b.titled {
		p, _ := v.resolve(at)
		start, end = point{p, 0}, point{p, math.MaxInt}
	}
	markSelected(rows, start, end)
	for i, r := range rows {
		if r.at.less(start.at) || end.at.less(r.at) || r.a < r.b || r.at.line < 0 || cells.Width(r.cells) >= v.w {
			continue
		}
		// A row without text shows that it is marked with one cell.
		rows[i].cells = append(r.cells, cells.Cell{G: " ", W: 1, Rep: true, Role: uint8(ntconsole.RoleSelection)})
	}
}

// hint is the prompt's row while at is marked: the keys that work there, as
// many as fit before the cursor.
func (v view) hint(at place) ntconsole.Line {
	const move, lines, cp, back = "↑↓ move", "→ lines", "ctrl+c copy", "esc back"
	b := v.feed.at(at.block)
	shared := at.line == lineShared
	var parts []string
	switch {
	case at.line >= 0:
		parts = []string{"↑↓ line", "shift+↑↓ select", cp, "← back"}
	case !shared && len(b.text) == 0:
		parts = []string{move, cp, back}
	case !shared && !b.titled:
		parts = []string{move, lines, cp, back}
	case shared && b.run.open, !shared && v.open(b):
		parts = []string{move, lines, "← close", cp, back}
	default:
		parts = []string{move, "→ open", cp, back}
	}
	const sep = " · "
	text := strings.Join(parts, sep)
	for len(parts) > 1 && cells.Width(cells.Append(nil, text, 0, 0)) > v.w-1 {
		parts = parts[:len(parts)-1]
		text = strings.Join(parts, sep)
	}
	n := 0
	fits, _ := cells.Fit(nil, text, 0, 0, max(0, v.w-1))
	for _, cell := range fits {
		n = cell.Off + cell.N
	}
	return ntconsole.Line{{Text: text[:n], Role: ntconsole.RoleMuted}}
}

// browseKeys handles a key while browsing, and reports whether it means
// something there. Any other goes back to the prompt.
func (c *Console) browseKeys(k ntconsole.Key) bool {
	inLines := c.mark.at.line >= 0
	switch {
	case isKey(k, ntconsole.ModShift, ntconsole.KeyUp):
		c.selectOn(true)
	case isKey(k, ntconsole.ModShift, ntconsole.KeyDown):
		c.selectOn(false)
	case isKey(k, ntconsole.ModCtrl, 'c'):
		c.copyMark()
		c.stopBrowsing(false)
		return true
	case isKey(k, 0, ntconsole.KeyUp), c.Keys.Browse.Matches(k): // held down, it goes on
		c.ClearSelection()
		c.moveMark(-1)
	case isKey(k, 0, ntconsole.KeyDown):
		c.ClearSelection()
		c.moveMark(1)
	case isKey(k, 0, ntconsole.KeyEnter), isKey(k, 0, ntconsole.KeyRight), isKey(k, 0, ntconsole.KeyLeft):
		c.ClearSelection()
		if p, ok := c.enterMark(k.Code); ok {
			c.toggle(p)
		}
	case isKey(k, 0, ntconsole.KeyEsc):
		if c.mark.at.line < 0 {
			c.stopBrowsing(false)
			return true
		}
		c.mark.at.line = lineTitle
	default:
		return false
	}
	c.showMark(inLines && c.mark.at.line == lineTitle)
	return true
}

// moveMark moves the mark one block, or in a block's lines one line. Down from
// the last block goes back to the prompt.
func (c *Console) moveMark(by int) {
	v := c.begin()
	defer c.Feed.mu.Unlock()
	if !c.findMark(v) {
		return
	}
	m := &c.mark
	if m.at.line >= 0 {
		m.at.line += by
		if b := v.feed.at(m.at.block); m.at.line < b.base || m.at.line >= b.base+len(b.text) {
			m.at.line -= by
		}
		return
	}
	step := view.nextStop
	if by < 0 {
		step = view.prevStop
	}
	switch p, ok := step(v, m.at); {
	case ok:
		m.home = nil
		m.at = p
		m.run = v.feed.at(p.block).run
	case by > 0:
		c.goHome()
		c.mark = mark{}
	}
}

// enterMark moves the mark into or out of a block's lines, for enter, right or
// left, or returns the title or shared row that the key opens or closes.
func (c *Console) enterMark(key rune) (toggle place, ok bool) {
	v := c.begin()
	defer c.Feed.mu.Unlock()
	if !c.findMark(v) {
		return place{}, false
	}
	m := &c.mark
	b := v.feed.at(m.at.block)
	shared := m.at.line == lineShared
	open, empty := v.open(b), len(b.text) == 0
	if shared {
		open, empty = b.run.open, false
	}
	switch {
	case key == ntconsole.KeyEnter:
		if b.titled && m.at.line >= 0 {
			m.at.line = lineTitle
		}
		return m.at, b.titled
	case key == ntconsole.KeyLeft && m.at.line >= 0:
		m.at.line = lineTitle
	case key == ntconsole.KeyLeft:
		return m.at, b.titled && open && !empty
	case m.at.line >= 0 || empty:
	case !open:
		return m.at, true
	case shared:
		m.at.line = lineTitle
	default:
		c.goHome()
		m.at.line = c.firstInView(v, b)
	}
	return place{}, false
}

// firstInView is the first line of b that begins in view, or its first line.
func (c *Console) firstInView(v view, b *Block) int {
	top, bottom, _, _ := c.window(v, c.h-1)
	if top.p.block != b.id || top.p.line < 0 {
		return b.base
	}
	if p := (place{b.id, top.p.line + 1}); top.i > 0 && p.line < b.base+len(b.text) && !bottom.less(rowAt{p, 0}) {
		return p.line
	}
	return top.p.line
}

// selectOn selects whole lines from what is marked on, or takes the selection
// to the next line, or with back set to the one before.
func (c *Console) selectOn(back bool) {
	selecting := c.HasSelection()
	v := c.begin()
	defer c.Feed.mu.Unlock()
	if !c.findMark(v) {
		return
	}
	first, last, ok := c.markRows(v)
	if !ok {
		return
	}
	from, to, step := first.p, last.p, view.next
	if back {
		from, to, step = last.p, first.p, view.prev
	}
	p, ok := step(v, to)
	if ok && p.line == lineLost { // not text
		p, ok = step(v, p)
	}
	if ok && p.block != pendingBlock {
		to = p
	}
	anchor := c.sel.anchor
	c.selectLines(v, from, to)
	if selecting {
		c.sel.anchor = anchor
	}
}

// copyMark copies the marked line, or the marked block's text, open or not, or
// its title if it has none.
func (c *Console) copyMark() {
	v := c.begin()
	text := ""
	if c.findMark(v) {
		b := v.feed.at(c.mark.at.block)
		switch line := c.mark.at.line; {
		case line >= 0 || line == lineShared:
			text = v.text(c.mark.at)
		case len(b.text) > 0:
			var all strings.Builder
			for i := range b.text {
				all.WriteString(strings.TrimRight(b.at(i).line.Text(), " "))
				all.WriteByte('\n')
			}
			text = strings.TrimRight(all.String(), "\n")
		default:
			text = v.text(c.mark.at)
		}
	}
	c.Feed.mu.Unlock()
	if text = strings.TrimRight(text, " "); strings.TrimSpace(text) != "" {
		c.copyText(text)
	}
}
