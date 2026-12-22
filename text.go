// Copyright (c) 2026 Neomantra Corp.

package ntconsole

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
