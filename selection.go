// Copyright (c) 2026 Neomantra Corp.

package ntconsole

import (
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/charmbracelet/x/ansi"
)

// MouseAction is what a [Mouse] event did.
type MouseAction uint8

// Mouse actions. Press, drag and release are of the primary (left) button;
// hosts drop the other buttons.
const (
	MousePress     MouseAction = iota // the button went down
	MouseDrag                         // the pointer moved with the button down
	MouseRelease                      // the button came up
	MouseWheelUp                      // the wheel turned away from the user
	MouseWheelDown                    // the wheel turned toward the user
)

// Mouse is one pointer event, independent of any UI toolkit. X and Y are the
// cell from the top-left of the console's own area (its frame included), as
// drawn by [LayoutFramed] or a renderer built on it; a host converts its
// pixel or terminal coordinates to these. They may lie outside the area
// while a drag goes on. Time is when it happened, for double and triple
// clicks; the zero Time means now.
type Mouse struct {
	Action MouseAction
	X, Y   int
	Time   time.Time
}

const (
	// multiClickTime is how soon a press on the same cell counts as the next
	// click of a double or triple click.
	multiClickTime = 500 * time.Millisecond
	// wheelStep is the rows a turn of the wheel scrolls.
	wheelStep = 3
)

// selPos is a place in the log's logical text: a line's id (see
// Log.textAt) and a byte offset into its text.
type selPos struct{ line, off int }

// selSpan is the bytes [a, b) of one line's text: the grapheme, word or line
// a press or a drag landed on (a == b past the end of a row's text).
type selSpan struct{ line, a, b int }

func (s selSpan) start() selPos { return selPos{s.line, s.a} }
func (s selSpan) end() selPos   { return selPos{s.line, s.b} }

// selection is the mouse selection over the log. Its anchors are logical
// (a line's id and a byte offset into its text), not screen rows, so it
// survives scrolling, resizing and new output, a writer's unterminated
// line included.
type selection struct {
	on       bool // there is a selection: it is drawn and can be copied
	dragging bool // the button went down in the log and is not up yet
	edge     int  // the last drag was above (-1) or below (+1) the log, else 0
	anchor   selSpan
	head     selSpan

	// The last press, to count double and triple clicks.
	lastAt       time.Time
	lastX, lastY int
	clicks       int
}

// ordPos is a selPos placed in the log's drawing order: the line's index
// in Log.order.
type ordPos struct{ idx, off int }

func (p ordPos) less(q ordPos) bool { return p.idx < q.idx || p.idx == q.idx && p.off < q.off }

// bounds places the selection in lines (Log.order): from the earlier of the
// anchor's and the head's starts to the later of their ends. An end whose
// line is gone (evicted: older than every line held) is at the start of
// the first line. ok is false when both ends' lines are gone.
func (s *selection) bounds(lines []logLine) (start, end ordPos, ok bool) {
	idx := map[int]int{}
	for i, ln := range lines {
		idx[ln.id] = i
	}
	place := func(line, off int) (ordPos, bool) {
		if i, ok := idx[line]; ok {
			return ordPos{i, off}, true
		}
		return ordPos{0, 0}, false
	}
	as, ok1 := place(s.anchor.line, s.anchor.a)
	ae, _ := place(s.anchor.line, s.anchor.b)
	hs, ok2 := place(s.head.line, s.head.a)
	he, _ := place(s.head.line, s.head.b)
	if !ok1 && !ok2 {
		return ordPos{}, ordPos{}, false
	}
	start, end = as, ae
	if hs.less(start) {
		start = hs
	}
	if end.less(he) {
		end = he
	}
	return start, end, true
}

// hitWhere is where a cell of the console's area is in its layout.
type hitWhere uint8

const (
	hitOutside hitWhere = iota // not in the area
	hitEmpty                   // in the area, with no log text shown
	hitLog                     // on a log row (or a blank row above the log text)
	hitAbove                   // above the log's rows (the frame's top edge)
	hitBelow                   // below them: the marker, list or prompt rows, the bottom edge
)

// hit maps cell (x, y) of s drawn in w×h cells in frame f to the log: the
// span of the grapheme under it, the start of the topmost log row for a cell
// above the log, the end of the bottom one below it, or a row's end past its
// text. Line numbers in the span are line ids.
func hit(s Screen, w, h int, f *Frame, x, y int) (selSpan, hitWhere) {
	if x < 0 || y < 0 || x >= w || y >= h {
		return selSpan{}, hitOutside
	}
	return hitAt(s, w, h, f, x, y)
}

// hitAt is hit for any y, and x in the area: a y above the area is above
// the log, and one below it below the log.
func hitAt(s Screen, w, h int, f *Frame, x, y int) (selSpan, hitWhere) {
	iw, ih := f.Inner(w, h)
	ox, oy := 0, 0
	if iw != w || ih != h {
		ox, oy = 1, 1
	}
	_, rows := layoutRows(s, iw, ih)
	top, bot := -1, -1
	for i, r := range rows {
		if r.line >= 0 {
			if top < 0 {
				top = i
			}
			bot = i
		}
	}
	if top < 0 {
		return selSpan{}, hitEmpty
	}
	cy := y - oy
	switch {
	case cy < 0:
		return rowStart(s, rows, top), hitAbove
	case cy > bot:
		return rowEnd(s, rows, bot), hitBelow
	case cy < top:
		// A blank row above the log text, which is drawn bottom-up.
		return rowStart(s, rows, top), hitLog
	}
	r := rows[cy]
	cx := x - ox
	if cx < 0 {
		return rowStart(s, rows, cy), hitLog
	}
	at := 0
	for _, c := range r.cells {
		if cx < at+c.w {
			if c.rep { // a repeated mark: the row's text starts after it
				return rowStart(s, rows, cy), hitLog
			}
			return selSpan{line: s.lineID(r.line), a: c.off, b: c.off + len(c.g)}, hitLog
		}
		at += c.w
	}
	return rowEnd(s, rows, cy), hitLog
}

// lineID is the log's id of s.Log[i]; -1 (no line) for a Screen the Model
// did not make.
func (s Screen) lineID(i int) int {
	if i < len(s.logIDs) {
		return s.logIDs[i]
	}
	return -1
}

// textCells is a row's cells without a repeated mark's.
func textCells(cs []cell) []cell {
	for len(cs) > 0 && cs[0].rep {
		cs = cs[1:]
	}
	return cs
}

// rowStart is the empty span at the start of log row i's text.
func rowStart(s Screen, rows []logRow, i int) selSpan {
	r := rows[i]
	r.cells = textCells(r.cells)
	off := 0
	if len(r.cells) > 0 {
		off = r.cells[0].off
	} else if i > 0 && rows[i-1].line == r.line {
		off = len(s.Log[r.line].Text()) // an empty row after a wrap
	}
	return selSpan{line: s.lineID(r.line), a: off, b: off}
}

// rowEnd is the empty span at the end of log row i's text.
func rowEnd(s Screen, rows []logRow, i int) selSpan {
	r := rows[i]
	r.cells = textCells(r.cells)
	off := 0
	if n := len(r.cells); n > 0 {
		c := r.cells[n-1]
		off = c.off + len(c.g)
	} else if i > 0 && rows[i-1].line == r.line {
		off = len(s.Log[r.line].Text())
	}
	return selSpan{line: s.lineID(r.line), a: off, b: off}
}

// Mouse applies one pointer event to the console drawn as s in w×h cells
// in frame f (nil for none): pass the Screen and the size and frame the host
// drew. It reports whether the console used it; a host gives an event it
// did not use to whatever else is under the pointer.
//
// A press on the log starts a selection, which a drag extends; a press
// twice on the same cell selects a word, three times the whole line.
// Dragging past the top or bottom of the log scrolls it one row per
// event (see [Model.DragPastEdge] for a pointer held still there). A release with text selected requests a copy of it (see
// [Model.TakeCopy]); the selection stays drawn until the next press, esc, or
// [Model.ClearSelection]. A press elsewhere in the area (the prompt, the
// frame) clears the selection. The wheel scrolls the log.
//
// The selection covers the log's lines only, not the prompt.
func (m *Model) Mouse(ev Mouse, s Screen, w, h int, f *Frame) bool {
	if ev.Time.IsZero() {
		ev.Time = time.Now()
	}
	sel := &m.sel
	iw, ih := f.Inner(w, h)
	switch ev.Action {
	case MouseWheelUp, MouseWheelDown:
		if ev.X < 0 || ev.Y < 0 || ev.X >= w || ev.Y >= h {
			return false
		}
		if ev.Action == MouseWheelUp {
			m.scrollRows(s, iw, ih, -wheelStep)
		} else {
			m.scrollRows(s, iw, ih, wheelStep)
		}
		return true
	case MousePress:
		sp, where := hit(s, w, h, f, ev.X, ev.Y)
		if where == hitOutside {
			return false
		}
		if sel.clicks > 0 && sel.clicks < 3 && ev.X == sel.lastX && ev.Y == sel.lastY &&
			ev.Time.Sub(sel.lastAt) >= 0 && ev.Time.Sub(sel.lastAt) <= multiClickTime {
			sel.clicks++
		} else {
			sel.clicks = 1
		}
		sel.lastAt, sel.lastX, sel.lastY = ev.Time, ev.X, ev.Y
		sel.on, sel.dragging, sel.edge = false, false, 0
		if where != hitLog {
			return true
		}
		sel.dragging = true
		switch sel.clicks {
		case 2:
			sp = m.wordAt(sp)
			sel.on = sp.a < sp.b
		case 3:
			if text, ok := m.Log.textAt(sp.line); ok {
				sp.a, sp.b = 0, len(text)
			}
			sel.on = true
		}
		sel.anchor, sel.head = sp, sp
		return true
	case MouseDrag:
		if !sel.dragging {
			return false
		}
		if w <= 0 || h <= 0 {
			return true
		}
		sp, where := hitAt(s, w, h, f, min(max(ev.X, 0), w-1), ev.Y)
		sel.edge = 0
		switch where {
		case hitEmpty:
			return true
		case hitAbove:
			sel.edge = -1
			m.scrollRows(s, iw, ih, -1)
		case hitBelow:
			sel.edge = 1
			m.scrollRows(s, iw, ih, 1)
		}
		if sp != sel.anchor {
			sel.on = true
		}
		sel.head = sp
		return true
	case MouseRelease:
		if !sel.dragging {
			return false
		}
		sel.dragging, sel.edge = false, 0
		if text, ok := m.Selection(); ok {
			m.requestCopy(text)
		}
		return true
	}
	return false
}

// wordAt widens sp, a grapheme of its line, to the word it is in: a run of
// letters, digits, marks and _ - . : / @ ~ + # %, or a run of spaces. Any
// other grapheme is a word of its own.
func (m *Model) wordAt(sp selSpan) selSpan {
	text, ok := m.Log.textAt(sp.line)
	if !ok || sp.a >= len(text) {
		return sp
	}
	type g struct {
		a, b  int
		class int
	}
	var gs []g
	at := -1
	for off, rest := 0, text; rest != ""; {
		cl, _ := ansi.FirstGraphemeCluster(rest, ansi.GraphemeWidth)
		if cl == "" {
			cl = rest[:1]
		}
		if off <= sp.a && sp.a < off+len(cl) {
			at = len(gs)
		}
		gs = append(gs, g{off, off + len(cl), wordClass(cl)})
		off += len(cl)
		rest = rest[len(cl):]
	}
	if at < 0 {
		return sp
	}
	cls := gs[at].class
	if cls == 0 {
		return selSpan{line: sp.line, a: gs[at].a, b: gs[at].b}
	}
	i, j := at, at
	for i > 0 && gs[i-1].class == cls {
		i--
	}
	for j < len(gs)-1 && gs[j+1].class == cls {
		j++
	}
	return selSpan{line: sp.line, a: gs[i].a, b: gs[j].b}
}

// wordClass is 1 for a word grapheme, 2 for a space and 0 for any other.
func wordClass(g string) int {
	r, _ := utf8.DecodeRuneInString(g)
	switch {
	case r == ' ':
		return 2
	case unicode.IsLetter(r), unicode.IsDigit(r), unicode.IsMark(r), strings.ContainsRune("_-.:/@~+#%", r):
		return 1
	}
	return 0
}

// HasSelection reports whether text is selected. A selection whose lines
// have all left the log (evicted or cleared) ends.
func (m *Model) HasSelection() bool {
	if m.sel.on {
		if _, _, ok := m.sel.bounds(m.Log.order()); !ok {
			m.sel.on = false
		}
	}
	return m.sel.on
}

// ClearSelection drops the selection, and ends a drag going on.
func (m *Model) ClearSelection() { m.sel.on, m.sel.dragging, m.sel.edge = false, false, 0 }

// DragPastEdge reports whether a selection drag is going on with its last
// event above or below the log. Pointers held still send no events, so a
// host that wants the log to keep scrolling then sends the last drag event
// again on a timer of its own (a few times a second).
func (m *Model) DragPastEdge() bool { return m.sel.dragging && m.sel.edge != 0 }

// Selection returns the selected text: the selected part of each line, its
// trailing spaces trimmed, joined by newlines. A wrapped line is one line,
// and a writer's unterminated line is taken as it stands. ok is false when
// nothing is selected, or the selection is all gone from the log or blank.
func (m *Model) Selection() (text string, ok bool) {
	if !m.sel.on {
		return "", false
	}
	lines := m.Log.order()
	start, end, ok := m.sel.bounds(lines)
	if !ok {
		m.sel.on = false
		return "", false
	}
	var b strings.Builder
	for i := start.idx; i <= end.idx; i++ {
		t := lines[i].text
		lo, hi := 0, len(t)
		if i == start.idx {
			lo = min(start.off, len(t))
		}
		if i == end.idx {
			hi = min(end.off, len(t))
		}
		if i > start.idx {
			b.WriteByte('\n')
		}
		if lo < hi {
			b.WriteString(strings.TrimRight(t[lo:hi], " "))
		}
	}
	text = strings.TrimRight(b.String(), "\n")
	return text, strings.TrimSpace(text) != ""
}

// markSelection gives the selected parts of s.Log RoleSelection.
func (m *Model) markSelection(s *Screen) {
	if !m.sel.on {
		return
	}
	lines := m.Log.order()
	start, end, ok := m.sel.bounds(lines)
	if !ok {
		m.sel.on = false
		return
	}
	at := make(map[int]int, end.idx-start.idx+1)
	for i := start.idx; i <= end.idx; i++ {
		at[lines[i].id] = i
	}
	for i := range s.Log {
		if i >= len(s.logIDs) {
			break
		}
		k, ok := at[s.logIDs[i]]
		if !ok {
			continue
		}
		lo, hi := 0, 1<<30
		if k == start.idx {
			lo = start.off
		}
		if k == end.idx {
			hi = end.off
		}
		s.Log[i] = markLine(s.Log[i], lo, hi)
	}
}

// markLine returns l with the bytes [lo, hi) of its text in RoleSelection,
// splitting spans as needed.
func markLine(l Line, lo, hi int) Line {
	if lo >= hi {
		return l
	}
	out := make(Line, 0, len(l)+2)
	off := 0
	for _, sp := range l {
		a, b := off, off+len(sp.Text)
		off = b
		s, e := max(a, lo), min(b, hi)
		if s >= e {
			out = append(out, sp)
			continue
		}
		if s > a {
			out = append(out, Span{Text: sp.Text[:s-a], Role: sp.Role})
		}
		out = append(out, Span{Text: sp.Text[s-a : e-a], Role: RoleSelection})
		if e < b {
			out = append(out, Span{Text: sp.Text[e-a:], Role: sp.Role})
		}
	}
	return out
}

// requestCopy asks the host to put text on the clipboard.
func (m *Model) requestCopy(text string) { m.copyText, m.copyWanted = text, true }

// TakeCopy returns the text a mouse release or a command ([Ctx.Copy]) asked
// to be copied to the clipboard since the last call, and whether there is
// any. Writing the clipboard is the host's work (teaconsole.Copy for Bubble
// Tea); a host calls TakeCopy after Update and Mouse.
func (m *Model) TakeCopy() (text string, ok bool) {
	text, ok = m.copyText, m.copyWanted
	m.copyText, m.copyWanted = "", false
	return text, ok
}
