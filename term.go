// Copyright (c) 2026 Neomantra Corp.

package ntconsole

import (
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/charmbracelet/x/ansi"

	"nimbleterminal.dev/ntconsole/internal/cells"
)

// Color is an optional ANSI 256-color palette index. The zero Color is unset
// (the terminal default), so index 0 needs Set.
type Color struct {
	Set     bool
	ANSI256 uint8
}

// Style is a terminal text style.
type Style struct {
	FG, BG               Color
	Bold, Faint, Reverse bool
}

// Render wraps text in the SGR codes for s and a reset. The zero Style, and
// empty text, are returned unchanged.
func (s Style) Render(text string) string {
	if text == "" || s == (Style{}) {
		return text
	}
	b := make([]byte, 0, len(text)+24)
	b = append(b, "\x1b["...)
	first := true
	add := func(code string) {
		if !first {
			b = append(b, ';')
		}
		first = false
		b = append(b, code...)
	}
	if s.Bold {
		add("1")
	}
	if s.Faint {
		add("2")
	}
	if s.Reverse {
		add("7")
	}
	if s.FG.Set {
		add("38;5;" + strconv.Itoa(int(s.FG.ANSI256)))
	}
	if s.BG.Set {
		add("48;5;" + strconv.Itoa(int(s.BG.ANSI256)))
	}
	if first {
		// Only unset colors: nothing to emit.
		return text
	}
	b = append(b, 'm')
	b = append(b, text...)
	b = append(b, "\x1b[m"...)
	return string(b)
}

// TermTheme maps each [Role] to a terminal [Style].
type TermTheme [numRoles]Style

// DefaultTermTheme returns the stock theme: normal text unstyled, accent cyan
// (75), selected bold, muted faint, error red, echo grey (245), prompt bold
// green (114), and the cursor and the mouse selection reversed.
func DefaultTermTheme() TermTheme {
	return TermTheme{
		RoleNormal:    {},
		RoleAccent:    {FG: Color{Set: true, ANSI256: 75}},
		RoleSelected:  {Bold: true},
		RoleMuted:     {Faint: true},
		RoleError:     {FG: Color{Set: true, ANSI256: 1}},
		RoleEcho:      {FG: Color{Set: true, ANSI256: 245}},
		RolePrompt:    {Bold: true, FG: Color{Set: true, ANSI256: 114}},
		RoleCursor:    {Reverse: true},
		RoleSelection: {Reverse: true},
	}
}

// RenderLine renders l with the styles in t. A role outside the theme renders
// unstyled. No wrapping is done.
func RenderLine(l Line, t TermTheme) string {
	var out string
	for _, sp := range l {
		if int(sp.Role) >= len(t) {
			out += sp.Text
			continue
		}
		out += t[sp.Role].Render(sp.Text)
	}
	return out
}

// moreBelow is the marker drawn on the log's last row while the view is
// scrolled back.
const moreBelow = "-- more below --"

// cell is one grapheme of a rendered row.
type cell = cells.Cell

// cellsOf splits l into graphemes with their display widths: see
// [cells.Append].
func cellsOf(l Line) []cell {
	var cs []cell
	off := 0
	for _, sp := range l {
		cs = cells.Append(cs, sp.Text, off, uint8(sp.Role))
		off += len(sp.Text)
	}
	return cs
}

// lineOfCells joins cells back into a Line, merging runs of one role.
func lineOfCells(cs []cell) Line {
	var l Line
	for len(cs) > 0 {
		var text string
		var role uint8
		if text, role, cs = cells.Run(cs); text != "" {
			l = append(l, Span{Text: text, Role: Role(role)})
		}
	}
	return l
}

// wrapMarked breaks a line into rows, each with its mark: see
// [cells.WrapMarked].
func wrapMarked(cs []cell, mark, w int) [][]cell { return cells.WrapMarked(cs, mark, w) }

// promptCells returns the prompt's cells for a row of w cells: the cursor's
// cell drawn with RoleCursor (a blank one after the end of the text, or in
// place of a grapheme that is zero-width or wider than the row), scrolled
// sideways just far enough to show it. A window never cuts a grapheme.
func promptCells(s Screen, w int) []cell {
	cs := cellsOf(s.Prompt)
	ci := len(cs)
	for i, c := range cs {
		if c.Off+c.N > s.Cursor {
			ci = i
			break
		}
	}
	if ci == len(cs) || cs[ci].W > w || cs[ci].W == 0 {
		blank := cell{G: " ", W: 1, Role: uint8(RoleCursor)}
		if ci == len(cs) {
			cs = append(cs, blank)
		} else {
			cs[ci] = blank
		}
	} else {
		cs[ci].Role = uint8(RoleCursor)
	}
	if cells.Width(cs) <= w {
		return cs
	}
	a, b := ci, ci+1
	sum := cs[ci].W
	for a > 0 && sum+cs[a-1].W <= w {
		a--
		sum += cs[a].W
	}
	for b < len(cs) && sum+cs[b].W <= w {
		sum += cs[b].W
		b++
	}
	return cs[a:b]
}

// listCells lays out one list row in w cells: the label at the left and, when
// the line ends in a note (a muted span after a separator), the note flush
// right with at least two cells between them. Both are cut to fit.
func listCells(l Line, w int) []cell {
	label, note := l, Line(nil)
	if n := len(l); n >= 3 && l[n-1].Role == RoleMuted {
		label, note = l[:n-2], l[n-1:]
	}
	lc := cells.Truncate(cellsOf(label), w)
	if len(note) == 0 {
		return lc
	}
	lw := cells.Width(lc)
	nc := cells.Truncate(cellsOf(note), w-lw-2)
	if len(nc) == 0 {
		return lc
	}
	row := append([]cell(nil), lc...)
	row = append(row, cells.Spaces(w-lw-cells.Width(nc))...)
	return append(row, nc...)
}

// wrapped is a question's lines as marked rows of at most w cells. The Model
// keeps it between frames for its question, since wrapping one that holds a
// whole file takes many times as long as the rest of a frame. It does not change
// once made.
type wrapped struct {
	lines []Line
	w     int
	rows  []Line
}

// The marks of a question's rows. Of all of them only the first row of its
// text starts at the left edge, so that no words in a question can be laid out
// to look like the start of one. A continued row of the text starts with two
// spaces and every row of the body with bodyMark.
const (
	markW     = 2    // the cells a mark takes
	bodyMark  = "│ " // in RoleMuted
	minMarked = 8    // rows of fewer cells have no marks
)

func wrapLines(lines []Line, w int) *wrapped {
	k := &wrapped{lines: lines, w: w}
	textMark := Line{{Text: strings.Repeat(" ", markW)}}
	body := Line{{Text: bodyMark, Role: RoleMuted}}
	textW := cells.Width(fitCells(cellsOf(textMark), w))
	bodyW := cells.Width(fitCells(cellsOf(body), w))
	for i, l := range lines {
		mark, hang := body, bodyW
		if i == 0 {
			mark, hang = textMark, textW
		}
		if w < minMarked {
			mark, hang = nil, 0
		}
		cs := fitCells(cellsOf(l), w-hang)
		var rows [][]cell
		if i == 0 {
			rows = cells.WrapHanging(cs, w, hang)
		} else {
			rows = cells.Wrap(cs, w-hang)
		}
		for j, r := range rows {
			row := lineOfCells(r)
			if i > 0 || j > 0 {
				row = append(slices.Clip(mark), row...)
			}
			k.rows = append(k.rows, row)
		}
	}
	return k
}

// fitCells makes each of cs, of a question's row of at most most cells, as wide
// as a terminal may draw it. One that counts by wcwidth, as Bubble Tea does
// until the terminal says that it counts by graphemes, adds up the characters of
// a grapheme: a family emoji is eight cells to it, and a letter with a spacing
// vowel sign two. A row that was full by graphemes would be cut at its edge,
// with words that nobody has then seen. So a cell is given the larger count, and
// a grapheme that is wider than a row is split into its parts, which can go on
// rows of their own. Its text is all there, though such a terminal, and one that
// counts by graphemes, may draw the parts apart. One that counts no cells by
// graphemes, and would not be drawn, keeps the characters that show. cs may be
// changed.
func fitCells(cs []cell, most int) []cell {
	var out []cell
	done := 0 // the cells of cs that are in out
	for i, c := range cs {
		if len(c.G) == 1 {
			continue // a single byte has one count
		}
		if c.W == 0 {
			// Left in a question only when it shows even by itself, as
			// U+1171E does.
			c.G = cells.Visible(c.G)
			cs[i].G = c.G
		}
		switch wc := ansi.StringWidthWc(c.G); {
		case wc <= c.W:
		case wc <= most:
			cs[i].W = wc
		default:
			out = appendParts(append(out, cs[done:i]...), c)
			done = i + 1
		}
	}
	if done == 0 {
		return cs
	}
	return append(out, cs[done:]...)
}

// appendParts appends c to dst as one cell for each of its characters that has
// a width by wcwidth. Those without one stay with the character before, or, at
// the start, with the one after.
func appendParts(dst []cell, c cell) []cell {
	for s := c.G; s != ""; {
		n, wide := 0, false // wide once the part has a character with a width
		for n < len(s) {
			_, size := utf8.DecodeRuneInString(s[n:])
			if ansi.StringWidthWc(s[n:n+size]) > 0 {
				if wide {
					break
				}
				wide = true
			}
			n += size
		}
		p := c
		p.G, p.N = s[:n], n
		p.W = max(ansi.StringWidth(p.G), ansi.StringWidthWc(p.G))
		dst = append(dst, p)
		c.Off += n
		s = s[n:]
	}
	return dst
}

// questionRows returns all the rows of s.Question, wrapped to w cells: those
// kept, unless they are for another width or the host has changed the lines.
func questionRows(s Screen, w int) []Line {
	k := s.questionKept
	if k == nil || k.w != w || !slices.EqualFunc(k.lines, s.Question, slices.Equal[Line]) {
		k = wrapLines(s.Question, w)
	}
	return k.rows
}

// questionWindow is which of a question's rows show in spare rows: n from top,
// and never past the last full page.
func questionWindow(all, top, spare int) (from, n int) {
	n = max(0, min(all, spare))
	return max(0, min(top, all-n)), n
}

// listRegion returns the popup above the prompt: the title row, nil when
// there is none or no room for it, and the list rows. Together they are at
// most listRows rows (menuRows with a title line) and at most spare rows.
// A title needs a row of its own beside one list row. When the list has to
// be cut it is windowed to keep the selected row, if any, in view.
//
// A question takes the popup's place: the rows are its own (see
// [questionWindow]), and there is no title.
func listRegion(s Screen, w, spare int) (title []cell, rows []Line) {
	if s.Question != nil {
		all := questionRows(s, w)
		top, n := questionWindow(len(all), s.questionTop, spare)
		rows = make([]Line, 0, n)
		for _, l := range all[top : top+n] {
			rows = append(rows, slices.Clone(l)) // the caller may change it
		}
		return nil, rows
	}
	most := min(spare, listRows)
	if s.ListTitle != nil {
		most = min(spare, menuRows)
	}
	if most <= 0 || len(s.List) == 0 {
		return nil, nil
	}
	if s.ListTitle != nil && most >= 2 {
		role := RoleNormal
		if len(s.ListTitle) > 0 {
			role = s.ListTitle[0].Role
		}
		title = cells.Truncate(cellsOf(s.ListTitle), w)
		for pad := cells.Width(title); pad < w; pad++ {
			title = append(title, cell{G: " ", W: 1, Role: uint8(role)})
		}
		most--
	}
	n := min(len(s.List), most)
	start := 0
	for i, l := range s.List {
		if len(l) > 0 && l[0].Role == RoleSelected {
			start = max(0, i-n+1)
			break
		}
	}
	rows = make([]Line, 0, n)
	for _, l := range s.List[start : start+n] {
		rows = append(rows, lineOfCells(listCells(l, w)))
	}
	return title, rows
}

// Layout lays s out as exactly h rows of at most w display cells: the rows
// RenderTerm draws, before styling. The bottom row is the prompt, scrolled
// sideways to keep the cursor visible, its cursor cell a RoleCursor span.
// Above it sit up to six list rows, then the log, filled from the bottom up
// and wrapped by display width; when the view is scrolled back its last row
// is a "more below" marker. When Screen.ListTitle is set (the slash menu) it
// is drawn, padded to the full width, above the list rows, and the popup may
// be twelve rows rather than six. When Screen.Question is set its lines are
// drawn there instead, wrapped and their rows marked (see [Screen]), in as many
// rows as they need and there are. It is the cell renderers' layout: RenderTerm
// (terminal) and tinyconsole (TinyBubbles) both draw these rows. Wrapping and
// the prompt's scroll are renderer work and happen here, never in the Model's
// text or its Screen; the Model calls this code to place the mouse and to scroll
// by rows.
func Layout(s Screen, w, h int) []Line {
	out, _ := layoutRows(s, w, h)
	return out
}

// logRow is where a row of the log in a layout comes from: the index in
// Screen.Log of the line it shows part of, and its cells, whose offsets
// are into that line's text. Rows that are not log rows have line -1.
type logRow struct {
	line  int
	cells []cell
}

// layoutRows is [Layout], with the source of every row: rows[i] is out[i]'s.
func layoutRows(s Screen, w, h int) (out []Line, rows []logRow) {
	if h <= 0 {
		return nil, nil
	}
	out = make([]Line, h)
	rows = make([]logRow, h)
	for i := range rows {
		rows[i].line = -1
	}
	if w <= 0 {
		return out, rows
	}
	out[h-1] = lineOfCells(promptCells(s, w))

	title, list := listRegion(s, w, h-1)
	nList := len(list)
	if title != nil {
		nList++
		out[h-1-nList] = lineOfCells(title)
	}
	copy(out[h-1-len(list):], list)

	logRows := h - 1 - nList
	if !s.Following && logRows > 0 {
		marker := cells.Truncate(cellsOf(Line{{Text: moreBelow, Role: RoleMuted}}), w)
		out[logRows-1] = lineOfCells(marker)
		logRows--
	}
	var tail []logRow // newest row first
	for i := len(s.Log) - 1; i >= 0 && len(tail) < logRows; i-- {
		wrapped := wrapMarked(cellsOf(s.Log[i]), s.logMark(i), w)
		if n := s.lastRows; i == len(s.Log)-1 && n > 0 && n < len(wrapped) {
			wrapped = wrapped[:n] // scrolled back to a row inside the line
		}
		for j := len(wrapped) - 1; j >= 0 && len(tail) < logRows; j-- {
			tail = append(tail, logRow{line: i, cells: wrapped[j]})
		}
	}
	for i, row := range tail {
		out[logRows-1-i] = lineOfCells(row.cells)
		rows[logRows-1-i] = row
	}
	return out, rows
}

// RenderTerm draws s as exactly h lines of at most w cells, joined by
// newlines, styled with t. The rows are those of [Layout]; see
// [RenderTermFramed] for a frame around them.
func RenderTerm(s Screen, w, h int, t TermTheme) string {
	return RenderTermFramed(s, w, h, t, nil)
}
