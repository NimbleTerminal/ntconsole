// Copyright (c) 2026 Neomantra Corp.

package ntconsole

import "nimbleterminal.dev/ntconsole/internal/cells"

// Scrolling by rows. The [Log] knows lines, not the rows they wrap onto, so
// on its own it scrolls by entries, which cannot show the first rows of an
// entry taller than the view. Told the size the console is drawn at, the
// Model scrolls it by rows instead, wrapping lines with the renderers' own
// code (as Model.Mouse does to find the text under the pointer).
//
// Following, F rows of the log are shown, up to its last row. Scrolled back,
// the marker takes one of them, and F-1 are.

// SetSize tells the Model the size the host draws the console at: the cells
// and the frame (nil for none) it passes to [RenderTermFramed] or another
// renderer. Call it whenever they change; a call with the same size does
// nothing. The scrolling keys then move the log by the rows drawn, pgup and
// pgdown by the page shown, and the oldest page stays a full one. Until it
// is called, or after a call with a zero size, they move by entries, and
// pgup and pgdown by [Model.PageSize]. A question cannot be read to its end
// then, so none can be answered (see [Model.Ask]) but one that was read before.
// A question goes back to its start when the width changes.
//
// Call it with a zero size when the console is hidden. The question that shows
// counts as not drawn yet when there is a size again, and so its 400 ms begin
// with the next frame. Otherwise they run out while nobody sees it, and the first
// key typed as the console opens can answer it.
func (m *Model) SetSize(w, h int, f *Frame) {
	w, h = f.Inner(w, h)
	if w > 0 && m.viewW > 0 && w != m.viewW {
		m.rewrapScroll(m.viewW, w)
	}
	if w != m.viewW && len(m.questions) > 0 {
		m.questions[0].top = 0
	}
	was := m.sized()
	m.viewW, m.viewH = max(0, w), max(0, h)
	if !was && m.sized() && len(m.questions) > 0 {
		m.unshow(m.questions[0])
	}
}

func (m *Model) sized() bool { return m.viewW > 0 && m.viewH > 0 }

// scrollKeys handles a scrolling key and reports whether k is one. A question
// that does not fit takes them before the log.
func (m *Model) scrollKeys(k Key) bool {
	if !m.sized() {
		return m.Log.Scroll(k, m.pageSize())
	}
	if _, ok := scrollKey(k, 1); !ok {
		return false
	}
	if m.scrollQuestion(func(page int) int { delta, _ := scrollKey(k, page); return delta }) {
		return true
	}
	var s Screen
	m.popup(&s)
	delta, _ := scrollKey(k, pageRows(s, m.viewW, m.viewH))
	m.scrollRows(s, m.viewW, m.viewH, delta)
	return true
}

// pageRows is the rows of log shown while scrolled back when s is drawn in
// w×h cells, at least one.
func pageRows(s Screen, w, h int) int {
	title, list := listRegion(s, w, h-1)
	rows := h - 1 - len(list)
	if title != nil {
		rows--
	}
	return max(1, rows-1)
}

// scrollRows scrolls the log, drawn with s's popup in w×h cells (no frame),
// delta rows: back when negative. It stops at the oldest page, and resumes
// following at the newest.
func (m *Model) scrollRows(s Screen, w, h, delta int) {
	if w <= 0 || h <= 0 {
		return
	}
	lines, bottom, scrolled := m.Log.position()
	if delta >= scrollAll || delta > 0 && !scrolled || len(lines) == 0 {
		m.Log.follow()
		return
	}
	r := rowWalk{lines: lines, w: w}
	var p rowPos
	switch {
	case delta <= -scrollAll: // the oldest page: no need to wrap the rest
	case scrolled:
		p = r.move(r.find(bottom), delta)
	default:
		// Following shows as many rows as a view scrolled to one row above
		// the last one, and the marker.
		p = r.move(r.last(), delta-1)
	}
	p, _ = r.fill(p, pageRows(s, w, h))
	m.settle(&r, p, true)
}

// fitScroll keeps a scrolled view full: when lines have left the top of the
// log, or the view has grown, so that rows would be blank above the oldest
// line, it moves the view down.
func (m *Model) fitScroll(s Screen) {
	if !m.sized() {
		return
	}
	lines, bottom, scrolled := m.Log.position()
	if !scrolled || len(lines) == 0 {
		return
	}
	r := rowWalk{lines: lines, w: m.viewW}
	if p, moved := r.fill(r.find(bottom), pageRows(s, m.viewW, m.viewH)); moved {
		m.settle(&r, p, false) // no signal: the host is drawing already
	}
}

// settle makes p the last row shown, or resumes following when that shows
// everything below the view's top.
func (m *Model) settle(r *rowWalk, p rowPos, signal bool) {
	if q := r.move(p, 1); q == r.last() {
		m.Log.follow()
		return
	}
	m.Log.scrollTo(logPos{id: r.lines[p.line].id, row: p.row}, signal)
}

// rewrapScroll keeps a view scrolled back into a line on the same text when
// the width goes from one to another: the last row shown becomes the one
// where that row's text begins, or the line's last if it was.
func (m *Model) rewrapScroll(from, to int) {
	lines, bottom, scrolled := m.Log.position()
	if !scrolled || len(lines) == 0 {
		return
	}
	was := rowWalk{lines: lines, w: from}
	p := was.find(bottom)
	if p.row == was.count(p.line)-1 {
		m.Log.scrollTo(logPos{id: lines[p.line].id, row: wholeLine}, false)
		return
	}
	off := 0
	if cs := cells.SkipRep(was.wrap(p.line)[p.row]); len(cs) > 0 {
		off = cs[0].Off
	}
	row := 0
	for i, cs := range (&rowWalk{lines: lines, w: to}).wrap(p.line) {
		if cs = cells.SkipRep(cs); len(cs) > 0 && cs[0].Off <= off {
			row = i
		}
	}
	m.Log.scrollTo(logPos{id: lines[p.line].id, row: row}, false)
}

// rowPos is one row of a wrapped log: the row-th (from 0) of the rows that
// the line-th line wraps onto.
type rowPos struct{ line, row int }

// rowWalk moves over the rows lines wrap onto in w cells, wrapping only the
// lines it passes.
type rowWalk struct {
	lines  []logLine
	w      int
	counts map[int]int
}

// wrap returns line i's rows, as the renderers' layout draws them.
func (r *rowWalk) wrap(i int) [][]cell {
	ln := r.lines[i]
	return wrapMarked(cellsOf(Line{{Text: ln.text}}), ln.mark, r.w)
}

func (r *rowWalk) count(i int) int {
	n, ok := r.counts[i]
	if !ok {
		n = len(r.wrap(i))
		if r.counts == nil {
			r.counts = map[int]int{}
		}
		r.counts[i] = n
	}
	return n
}

func (r *rowWalk) last() rowPos {
	i := len(r.lines) - 1
	return rowPos{i, r.count(i) - 1}
}

// find places p, a position in the log: at the oldest line when p's has left
// the log.
func (r *rowWalk) find(p logPos) rowPos {
	at := 0
	for i, ln := range r.lines {
		if ln.id == p.id {
			at = i
			break
		}
	}
	last := r.count(at) - 1
	if p.row == wholeLine {
		return rowPos{at, last}
	}
	return rowPos{at, min(p.row, last)}
}

// move is the row delta rows after p (before it when negative), stopping at
// the first and last rows.
func (r *rowWalk) move(p rowPos, delta int) rowPos {
	p, _ = r.moved(p, delta)
	return p
}

// moved is move, with the rows it stopped short of delta.
func (r *rowWalk) moved(p rowPos, delta int) (q rowPos, short int) {
	for delta < 0 {
		n := min(p.row, -delta)
		p.row -= n
		delta += n
		if delta == 0 || p.line == 0 {
			return p, -delta
		}
		delta++
		p = rowPos{p.line - 1, r.count(p.line-1) - 1}
	}
	for delta > 0 {
		n := min(r.count(p.line)-1-p.row, delta)
		p.row += n
		delta -= n
		if delta == 0 || p.line == len(r.lines)-1 {
			return p, delta
		}
		delta--
		p = rowPos{p.line + 1, 0}
	}
	return p, 0
}

// fill is p, the last row of a view of page rows, moved down as far as it
// takes to leave none of them blank, and whether it had to be.
func (r *rowWalk) fill(p rowPos, page int) (q rowPos, moved bool) {
	if _, short := r.moved(p, -(page - 1)); short == 0 {
		return p, false
	}
	return r.move(rowPos{}, page-1), true
}
