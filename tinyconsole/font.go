// Copyright (c) 2026 Neomantra Corp.

package tinyconsole

import (
	"image/color"

	"nimbleterminal.dev/tinybubbles"
	"tinygo.org/x/drivers"
)

//go:generate go run ./internal/bdfgen -o tiny5mono_glyphs.go fonts/Tiny5Mono.bdf

// GlyphSet is a font that can say which runes it draws. [Fill] substitutes
// for the runes a GlyphSet lacks; a font that is not a GlyphSet is assumed
// to draw everything.
type GlyphSet interface {
	HasGlyph(r rune) bool
}

// Tiny5Mono returns Tiny5 Mono by Stefan Schmidt (SIL Open Font License 1.1,
// see fonts/README.md) in its 6×9 cell: seven rows above the baseline and
// two below. It holds ASCII, Latin-1, General Punctuation, Arrows, the minus
// sign, Box Drawing, Block Elements and the marks ▸ ▾ ✓ ✗; any other rune
// draws as '?'. The table is generated from fonts/Tiny5Mono.bdf and needs no
// parsing at run time. The accented capitals of Latin-1 (À, É, Ñ, ...) are one
// row taller than the cell and lose their top row. The result is also a
// [GlyphSet].
func Tiny5Mono() tinybubbles.Font { return tiny5Font{} }

type tiny5Font struct{}

const tiny5Record = 2 + tiny5Height // rune, then the rows

func (tiny5Font) Size() (width, height int16) { return tiny5Width, tiny5Height }

func (tiny5Font) HasGlyph(r rune) bool { return tiny5Index(r) >= 0 }

func (tiny5Font) DrawGlyph(d drivers.Displayer, x, y int16, r rune, c color.RGBA) {
	i := tiny5Index(r)
	if i < 0 {
		i = tiny5Index('?')
	}
	rows := tiny5Glyphs[i*tiny5Record+2 : (i+1)*tiny5Record]
	for row := 0; row < len(rows); row++ {
		bits := rows[row]
		for col := int16(0); col < tiny5Width; col++ {
			if bits&(0x80>>col) != 0 {
				d.SetPixel(x+col, y+int16(row), c)
			}
		}
	}
}

// tiny5Index returns r's record index in tiny5Glyphs, or -1.
func tiny5Index(r rune) int {
	lo, hi := 0, len(tiny5Glyphs)/tiny5Record
	for lo < hi {
		mid := int(uint(lo+hi) >> 1)
		at := rune(tiny5Glyphs[mid*tiny5Record])<<8 | rune(tiny5Glyphs[mid*tiny5Record+1])
		switch {
		case at == r:
			return mid
		case at < r:
			lo = mid + 1
		default:
			hi = mid
		}
	}
	return -1
}

// fallback is the ASCII stand-in [Fill] uses for r when the font lacks it,
// or 0.
func fallback(r rune) rune {
	switch r {
	case '·':
		return '.'
	case '—', '–', '−':
		return '-'
	case '×':
		return 'x'
	case '│':
		return '|'
	case '→', '⇢':
		return '>'
	case '←':
		return '<'
	case '↑':
		return '^'
	case '↓', '✓':
		return 'v'
	case '°':
		return 'o'
	case '…':
		return '~'
	case '▸':
		return '+'
	case '▾':
		return '-'
	case '✗':
		return 'x'
	}
	return 0
}

// glyphFor is the rune Fill puts in a cell for r: r itself when f draws it
// (or cannot say), else its ASCII stand-in when f draws that, else '?'.
func glyphFor(f tinybubbles.Font, r rune) rune {
	gs, ok := f.(GlyphSet)
	if !ok || r == 0 || gs.HasGlyph(r) {
		return r
	}
	if a := fallback(r); a != 0 && gs.HasGlyph(a) {
		return a
	}
	return '?'
}
