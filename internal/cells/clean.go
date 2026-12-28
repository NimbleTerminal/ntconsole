// Copyright (c) 2026 Neomantra Corp.

package cells

import (
	"strings"
	"unicode/utf8"

	"github.com/charmbracelet/x/ansi"
)

// CleanForeign is s as one line that hides and disguises nothing, for text that
// somebody else may have written and a user judges by, as that of a question. It
// does more than [Sanitize]: a control sequence that is not ended loses only its
// start, the characters that set the direction of text go, and so do the
// invisible tags. No grapheme is left that counts no cells, since such a one is
// not drawn, whatever it holds: U+0600 and the letter after it are one. Of each,
// the characters that show are kept (see [Visible]).
func CleanForeign(s string) string {
	s = dropDisguises(Sanitize(OneLine(dropSequences(s))))
	if isASCII(s) {
		return s
	}
	var b strings.Builder
	b.Grow(len(s))
	for s != "" {
		g, w := FirstGrapheme(s)
		s = s[len(g):]
		if w == 0 {
			g = Visible(g)
		}
		b.WriteString(g)
	}
	return b.String()
}

func isASCII(s string) bool {
	for i := range len(s) {
		if s[i] >= utf8.RuneSelf {
			return false
		}
	}
	return true
}

// Visible is the characters of s that wcwidth gives a cell.
func Visible(s string) string {
	return strings.Map(func(r rune) rune {
		if ansi.StringWidthWc(string(r)) == 0 {
			return -1
		}
		return r
	}, s)
}

// dropDisguises takes the characters out of s that set the direction of text,
// and the tags, which no terminal draws.
func dropDisguises(s string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r == 0x061C, r == 0x200E, r == 0x200F, r >= 0x202A && r <= 0x202E, r >= 0x2066 && r <= 0x2069, // text direction
			r >= 0xE0000 && r <= 0xE007F: // tags
			return -1
		}
		return r
	}, s)
}

// dropSequences takes the control sequences out of s. Of one that is not ended
// it takes only the introducer: a terminal, and [Sanitize], would hide all that
// follows.
func dropSequences(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for s != "" {
		if n := sequence(s); n > 0 {
			s = s[n:]
			continue
		}
		r, n := utf8.DecodeRuneInString(s)
		b.WriteRune(r) // U+FFFD for a bad byte, which must not join another
		s = s[n:]
	}
	return b.String()
}

// The C1 controls that begin or end a control sequence. ESC and the byte 0x40
// below one mean the same: ESC [ is c1CSI.
const (
	c1DCS = 0x90
	c1SOS = 0x98
	c1CSI = 0x9b
	c1ST  = 0x9c // the end of a DCS, SOS, OSC, PM or APC
	c1OSC = 0x9d
	c1PM  = 0x9e
	c1APC = 0x9f
)

const escape = 0x1b

// introduces reports whether c, which is not part of a longer character, begins
// a control sequence.
func introduces(c byte) bool {
	switch c {
	case escape, c1DCS, c1SOS, c1CSI, c1OSC, c1PM, c1APC:
		return true
	}
	return false
}

// sequence returns how many bytes to drop at the start of s, 0 if no control
// sequence begins there: all of one that is ended, or else its introducer. It
// looks no further than the next introducer or line break.
func sequence(s string) int {
	if !introduces(s[0]) {
		return 0
	}
	kind, intro := s[0], 1
	if kind == escape && len(s) > 1 && s[1] < 0x60 && introduces(s[1]+0x40) {
		kind, intro = s[1]+0x40, 2
	}
	at := intro
	span := func(lo, hi byte) { // passes any bytes from lo to hi
		for at < len(s) && s[at] >= lo && s[at] <= hi {
			at++
		}
	}
	final := byte('@')
	switch kind {
	case c1CSI:
		span('0', '?')
	case escape:
		final = '0'
	default:
		if n := stringEnd(s[intro:], kind); n > 0 {
			return intro + n
		}
		return intro
	}
	span(' ', '/')
	if at < len(s) && s[at] >= final && s[at] <= '~' {
		return at + 1
	}
	return intro
}

// stringEnd returns where the string of a sequence of this kind ends in s, past
// its terminator; 0 if it is not ended.
func stringEnd(s string, kind byte) int {
	for i := 0; i < len(s); {
		r, n := utf8.DecodeRuneInString(s[i:])
		switch {
		case s[i] == c1ST, r == c1ST, r == '\a' && kind == c1OSC:
			return i + n
		case strings.HasPrefix(s[i:], "\x1b\\"):
			return i + 2
		case introduces(s[i]), r == '\n', r == '\r', r == 0x18, r == 0x1a: // the last two cancel it
			return 0
		}
		i += n
	}
	return 0
}
