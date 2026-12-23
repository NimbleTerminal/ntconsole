// Copyright (c) 2026 Neomantra Corp.

package ntconsole

import (
	"unicode/utf8"

	"github.com/charmbracelet/x/ansi"
)

// Role is the semantic color role of a [Span]. Renderers map roles to their
// own styles. The first four match TinyBubbles' Normal, Accent, Selected and
// Muted indices.
type Role uint8

// Roles.
const (
	RoleNormal Role = iota
	RoleAccent
	RoleSelected
	RoleMuted
	RoleError
	RoleEcho
	RolePrompt
	RoleCursor
	// RoleSelection marks text the user selected with the mouse (see
	// [Model.Mouse]). TinyBubbles has eight styles, so tinyconsole draws it
	// with RoleSelected's.
	RoleSelection
)

// numRoles is the number of roles, and the size of a theme.
const numRoles = 9

// Span is a run of text with one role.
type Span struct {
	Text string
	Role Role
}

// Line is a sequence of spans, drawn left to right.
type Line []Span

// firstGrapheme returns the grapheme cluster that s, which is not empty,
// starts with, and its width in cells. A byte that is not UTF-8 is one of its
// own, a cell wide: ansi's clusters would take the text after it in.
func firstGrapheme(s string) (g string, w int) {
	g, w = ansi.FirstGraphemeCluster(s, ansi.GraphemeWidth)
	if g != "" && utf8.ValidString(g) {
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
	return s[:n], ansi.StringWidth(s[:n])
}

// Text returns the line's plain text with all roles dropped.
func (l Line) Text() string {
	n := 0
	for _, s := range l {
		n += len(s.Text)
	}
	b := make([]byte, 0, n)
	for _, s := range l {
		b = append(b, s.Text...)
	}
	return string(b)
}
