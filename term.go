// Copyright (c) 2026 Neomantra Corp.

package ntconsole

import (
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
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
type cell struct {
	g   string
	w   int // display width in cells
	off int // byte offset of g in the line's text
	n   int // bytes of the text g stands for
	// rep marks a cell of a line's mark drawn again at the start of a row
	// the line wrapped onto: not part of the row's text for selection.
	rep  bool
	role Role
}

// cellsOf splits l into graphemes with their display widths. Tabs become a
// space, other control characters are dropped and bytes that are not UTF-8
// become U+FFFD, so no row depends on what a terminal makes of them.
func cellsOf(l Line) []cell {
	var cells []cell
	off := 0
	for _, sp := range l {
		s, o := sp.Text, off
		for s != "" {
			g, w := firstGrapheme(s)
			n := len(g)
			s = s[n:]
			at := o
			o += n
			switch r, _ := utf8.DecodeRuneInString(g); {
			case r == '\t':
				g, w = " ", 1
			case unicode.IsControl(r): // \r\n too, which is one grapheme
				continue
			case r == utf8.RuneError:
				g, w = "\uFFFD", 1
			}
			cells = append(cells, cell{g: g, w: w, role: sp.Role, off: at, n: n})
		}
		off += len(sp.Text)
	}
	return cells
}

func cellsWidth(cs []cell) int {
	n := 0
	for _, c := range cs {
		n += c.w
	}
	return n
}

// spacer returns n space cells.
func spacer(n int) []cell {
	cs := make([]cell, n)
	for i := range cs {
		cs[i] = cell{g: " ", w: 1}
	}
	return cs
}

// truncCells returns the longest prefix of cs that fits in w cells.
func truncCells(cs []cell, w int) []cell {
	n := 0
	for i, c := range cs {
		if n+c.w > w {
			return cs[:i]
		}
		n += c.w
	}
	return cs
}

// lineOfCells joins cells back into a Line, merging runs of one role. A
// grapheme with no width is left out: it has nothing of its own to show, and
// would join the one drawn before it.
func lineOfCells(cs []cell) Line {
	var l Line
	var b strings.Builder
	flush := func(role Role) {
		if b.Len() > 0 {
			l = append(l, Span{Text: b.String(), Role: role})
			b.Reset()
		}
	}
	for i, c := range cs {
		if i > 0 && c.role != cs[i-1].role {
			flush(cs[i-1].role)
		}
		if c.w > 0 {
			b.WriteString(c.g)
		}
	}
	if len(cs) > 0 {
		flush(cs[len(cs)-1].role)
	}
	return l
}

// wrapCells breaks cs into rows of at most w cells. It breaks after a space
// when the row has one past its first word, and otherwise inside the word.
// A grapheme wider than w is dropped.
func wrapCells(cs []cell, w int) [][]cell {
	var rows [][]cell
	var row []cell
	rowW := 0
	lastSpace := -1 // index in row of its last space that follows a word
	seenWord := false
	trim := func(r []cell) []cell {
		for len(r) > 0 && r[len(r)-1].g == " " {
			r = r[:len(r)-1]
		}
		return r
	}
	for _, c := range cs {
		if c.w > w {
			continue
		}
		wrapped := false
		if rowW+c.w > w {
			wrapped = true
			if c.g != " " && lastSpace >= 0 {
				rest := append([]cell(nil), row[lastSpace+1:]...)
				rows = append(rows, trim(row[:lastSpace]))
				row, rowW = rest, cellsWidth(rest)
				if rowW+c.w > w {
					// The dropped head was narrower than c (a zero-width
					// word), so c still does not fit after the carried tail.
					rows = append(rows, row)
					row, rowW = nil, 0
				}
			} else {
				rows = append(rows, trim(row))
				row, rowW = nil, 0
			}
			lastSpace, seenWord = -1, rowW > 0
		}
		if wrapped && c.g == " " {
			continue
		}
		if c.g == " " {
			if seenWord {
				lastSpace = len(row)
			}
		} else {
			seenWord = true
		}
		row = append(row, c)
		rowW += c.w
	}
	return append(rows, row)
}

// wrapMarked is wrapCells for a line whose first mark bytes are its mark:
// the rest is wrapped to the width the mark leaves, and every row starts with
// the mark, the rows after the first with copies of its cells (rep). A mark
// that leaves no room is wrapped as plain text.
func wrapMarked(cs []cell, mark, w int) [][]cell {
	n := 0
	for n < len(cs) && cs[n].off < mark {
		n++
	}
	mw := cellsWidth(cs[:n])
	if n == 0 || mw >= w {
		return wrapCells(cs, w)
	}
	head := cs[:n]
	rows := wrapCells(cs[n:], w-mw)
	for i, r := range rows {
		row := make([]cell, 0, n+len(r))
		for _, c := range head {
			c.rep = i > 0
			row = append(row, c)
		}
		rows[i] = append(row, r...)
	}
	return rows
}

// promptCells returns the prompt's cells for a row of w cells: the cursor's
// cell drawn with RoleCursor (a blank one after the end of the text, or in
// place of a grapheme that is zero-width or wider than the row), scrolled
// sideways just far enough to show it. A window never cuts a grapheme.
func promptCells(s Screen, w int) []cell {
	cs := cellsOf(s.Prompt)
	ci := len(cs)
	for i, c := range cs {
		if c.off+c.n > s.Cursor {
			ci = i
			break
		}
	}
	if ci == len(cs) || cs[ci].w > w || cs[ci].w == 0 {
		blank := cell{g: " ", w: 1, role: RoleCursor}
		if ci == len(cs) {
			cs = append(cs, blank)
		} else {
			cs[ci] = blank
		}
	} else {
		cs[ci].role = RoleCursor
	}
	if cellsWidth(cs) <= w {
		return cs
	}
	a, b := ci, ci+1
	sum := cs[ci].w
	for a > 0 && sum+cs[a-1].w <= w {
		a--
		sum += cs[a].w
	}
	for b < len(cs) && sum+cs[b].w <= w {
		sum += cs[b].w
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
	lc := truncCells(cellsOf(label), w)
	if len(note) == 0 {
		return lc
	}
	lw := cellsWidth(lc)
	nc := truncCells(cellsOf(note), w-lw-2)
	if len(nc) == 0 {
		return lc
	}
	row := append([]cell(nil), lc...)
	row = append(row, spacer(w-lw-cellsWidth(nc))...)
	return append(row, nc...)
}

// listRegion returns the popup above the prompt: the title row, nil when
// there is none or no room for it, and the list rows. Together they are at
// most listRows rows (menuRows with a title line) and at most spare rows.
// A title needs a row of its own beside one list row. When the list has to
// be cut it is windowed to keep the selected row, if any, in view.
func listRegion(s Screen, w, spare int) (title []cell, rows []Line) {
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
		title = truncCells(cellsOf(s.ListTitle), w)
		for pad := cellsWidth(title); pad < w; pad++ {
			title = append(title, cell{g: " ", w: 1, role: role})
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
// be twelve rows rather than six. It is the cell renderers' layout: RenderTerm
// (terminal) and tinyconsole (TinyBubbles) both draw these rows. Wrapping and
// the prompt's scroll are renderer work and happen here, never in the Model's
// text or its Screen; the Model calls this code to place the mouse and to
// scroll by rows.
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
		marker := truncCells(cellsOf(Line{{Text: moreBelow, Role: RoleMuted}}), w)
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
