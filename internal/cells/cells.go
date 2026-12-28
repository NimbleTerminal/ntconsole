// Copyright (c) 2026 Neomantra Corp.

// Package cells splits text into the cells it is drawn in, and wraps, cuts
// and cleans it. The console and its blocks share it, so that a line wraps
// the same in both.
package cells

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/charmbracelet/x/ansi"
)

// Cell is one grapheme of a rendered row.
type Cell struct {
	G   string
	W   int // display width in cells
	Off int // byte offset of G in the line's text
	N   int // bytes of the text G stands for
	// Rep marks a cell that is drawn but is not part of the line's text for
	// selection, such as a line's mark drawn again at the start of a row the
	// line wrapped onto.
	Rep  bool
	Role uint8
}

// Append splits text, a span that starts at byte off of its line, into
// graphemes with their display widths, and appends them to dst. Tabs become a
// space, other control characters are dropped and bytes that are not UTF-8
// become U+FFFD, so no row depends on what a terminal makes of them.
func Append(dst []Cell, text string, off int, role uint8) []Cell {
	for text != "" {
		g, w := FirstGrapheme(text)
		n := len(g)
		text = text[n:]
		at := off
		off += n
		switch r, _ := utf8.DecodeRuneInString(g); {
		case r == '\t':
			g, w = " ", 1
		case unicode.IsControl(r): // \r\n too, which is one grapheme
			continue
		case r == utf8.RuneError && !utf8.ValidString(g): // not U+FFFD itself, which may have marks
			g, w = "\uFFFD", 1
		}
		dst = append(dst, Cell{G: g, W: w, Role: role, Off: at, N: n})
	}
	return dst
}

// Run returns the text of the first run of one role in cs, which is not empty,
// and the cells after it. A grapheme with no width is left out of the text: it
// has nothing of its own to show, and would join the one drawn before it.
func Run(cs []Cell) (text string, role uint8, rest []Cell) {
	role = cs[0].Role
	n, size := 0, 0
	for n < len(cs) && cs[n].Role == role {
		size += len(cs[n].G)
		n++
	}
	var b strings.Builder
	b.Grow(size)
	for _, c := range cs[:n] {
		if c.W > 0 {
			b.WriteString(c.G)
		}
	}
	return b.String(), role, cs[n:]
}

// Width is the display width of cs.
func Width(cs []Cell) int {
	n := 0
	for _, c := range cs {
		n += c.W
	}
	return n
}

// Spaces returns n space cells.
func Spaces(n int) []Cell {
	cs := make([]Cell, n)
	for i := range cs {
		cs[i] = Cell{G: " ", W: 1}
	}
	return cs
}

// Truncate returns the longest prefix of cs that fits in w cells.
func Truncate(cs []Cell, w int) []Cell {
	n := 0
	for i, c := range cs {
		if n+c.W > w {
			return cs[:i]
		}
		n += c.W
	}
	return cs
}

// Fit appends to dst the longest start of text, a span that starts at byte off
// of its line, that fits in w cells, and says whether that is all of it. It is
// Truncate of Append, but reads no more of text than it appends.
func Fit(dst []Cell, text string, off int, role uint8, w int) (cs []Cell, all bool) {
	for used := 0; text != ""; {
		g, _ := FirstGrapheme(text)
		n := len(dst)
		dst = Append(dst, g, off, role)
		if len(dst) > n {
			if used += dst[n].W; used > w {
				return dst[:n], false
			}
		}
		text, off = text[len(g):], off+len(g)
	}
	return dst, true
}

// Wrap breaks cs into rows of at most w cells. It breaks after a space when
// the row has one past its first word, and otherwise inside the word. A
// grapheme wider than w is dropped.
func Wrap(cs []Cell, w int) [][]Cell { return WrapHanging(cs, w, 0) }

// WrapHanging is Wrap with every row after the first hang cells narrower, to
// leave room for what is put before them. A grapheme wider than those rows is
// dropped.
func WrapHanging(cs []Cell, w, hang int) [][]Cell {
	var rows [][]Cell
	var row []Cell
	rowW := 0
	lastSpace := -1 // index in row of its last space that follows a word
	seenWord := false
	trim := func(r []Cell) []Cell {
		for len(r) > 0 && r[len(r)-1].G == " " {
			r = r[:len(r)-1]
		}
		return r
	}
	later := w - hang
	limit := w // of the row being made
	for _, c := range cs {
		if c.W > later {
			continue
		}
		wrapped := false
		if rowW+c.W > limit {
			wrapped = true
			limit = later
			// What would be carried to the next row has to fit there.
			if c.G != " " && lastSpace >= 0 && Width(row[lastSpace+1:]) <= later {
				rest := append([]Cell(nil), row[lastSpace+1:]...)
				rows = append(rows, trim(row[:lastSpace]))
				row, rowW = rest, Width(rest)
				if rowW+c.W > limit {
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
		if wrapped && c.G == " " {
			continue
		}
		if c.G == " " {
			if seenWord {
				lastSpace = len(row)
			}
		} else {
			seenWord = true
		}
		row = append(row, c)
		rowW += c.W
	}
	return append(rows, row)
}

// Mark is how many of the cells of a line are its mark, its first mark bytes,
// when wrapped to w cells: none if they would leave no room. A character that
// begins in the mark is of it.
func Mark(cs []Cell, mark, w int) int {
	n := 0
	for n < len(cs) && cs[n].Off < mark {
		n++
	}
	if Width(cs[:n]) >= w {
		return 0
	}
	return n
}

// WrapMarked is Wrap for a line whose first mark bytes are its mark: the rest
// is wrapped to the width the mark leaves, and every row starts with the
// mark, the rows after the first with copies of its cells (Rep). A mark that
// leaves no room is wrapped as plain text.
func WrapMarked(cs []Cell, mark, w int) [][]Cell {
	n := Mark(cs, mark, w)
	if n == 0 {
		return Wrap(cs, w)
	}
	head := cs[:n]
	rows := Wrap(cs[n:], w-Width(head))
	for i, r := range rows {
		row := make([]Cell, 0, n+len(r))
		for _, c := range head {
			c.Rep = i > 0
			row = append(row, c)
		}
		rows[i] = append(row, r...)
	}
	return rows
}

// SkipRep is a row's cells without the Rep ones it starts with.
func SkipRep(cs []Cell) []Cell {
	for len(cs) > 0 && cs[0].Rep {
		cs = cs[1:]
	}
	return cs
}

// FirstGrapheme returns the grapheme cluster that s, which is not empty,
// starts with, and its width in cells. A byte that is not UTF-8 is one of its
// own, a cell wide: ansi's clusters would take the text after it in.
func FirstGrapheme(s string) (g string, w int) {
	g, w = ansi.FirstGraphemeCluster(s, ansi.GraphemeWidth)
	if g != "" && utf8.ValidString(g) {
		// The emoji selector makes a character two cells wide, but there is
		// none if g begins with one that has no width: a mark by itself.
		if strings.Contains(g, "\ufe0f") {
			if _, n := utf8.DecodeRuneInString(g); ansi.StringWidth(g[:n]) == 0 {
				w = 0
			}
		}
		return g, w
	}
	n := 0 // the bytes of g before the first that is not UTF-8
	for n < len(g) {
		r, size := utf8.DecodeRuneInString(g[n:])
		if r == utf8.RuneError && size == 1 {
			break
		}
		n += size
	}
	if n == 0 {
		return s[:1], 1
	}
	return FirstGrapheme(s[:n])
}

// Word returns the bytes [a, b) of the word of text around byte at: a run of
// letters, digits, marks and _ - . : / @ ~ + # %, or a run of spaces. Any
// other grapheme is a word of its own. Past the end of text there is none,
// and a and b are at.
func Word(text string, at int) (a, b int) {
	if at >= len(text) {
		return at, at
	}
	type g struct {
		a, b  int
		class int
	}
	var gs []g
	in := -1
	for off, rest := 0, text; rest != ""; {
		cl, _ := FirstGrapheme(rest)
		if off <= at && at < off+len(cl) {
			in = len(gs)
		}
		gs = append(gs, g{off, off + len(cl), wordClass(cl)})
		off += len(cl)
		rest = rest[len(cl):]
	}
	if in < 0 {
		return at, at
	}
	cls := gs[in].class
	if cls == 0 {
		return gs[in].a, gs[in].b
	}
	i, j := in, in
	for i > 0 && gs[i-1].class == cls {
		i--
	}
	for j < len(gs)-1 && gs[j+1].class == cls {
		j++
	}
	return gs[i].a, gs[j].b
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

// Sanitize removes every control sequence (SGR included), \r and the other
// control characters (C0, DEL and C1) from one line, except that a tab
// becomes one space. Colour comes only from roles. A byte that is not UTF-8
// becomes U+FFFD, or taking a control character out could join two of them
// into another.
func Sanitize(s string) string {
	if strings.IndexFunc(s, func(r rune) bool { return r < ' ' || r > '~' }) < 0 {
		return strings.Clone(s) // not a part of a text that the caller would then hold
	}
	return strings.Map(func(r rune) rune {
		switch {
		case r == '\t':
			return ' '
		case unicode.IsControl(r):
			return -1
		}
		return r
	}, ansi.Strip(s))
}

// OneLine replaces each run of line breaks in s with one space, and drops
// those at its ends.
func OneLine(s string) string {
	if !strings.ContainsAny(s, "\r\n") {
		return s
	}
	return strings.Join(strings.FieldsFunc(s, func(r rune) bool { return r == '\r' || r == '\n' }), " ")
}
