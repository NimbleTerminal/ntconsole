// Copyright (c) 2026 Neomantra Corp.

package ntconsole

import (
	"strings"

	"nimbleterminal.dev/ntconsole/internal/cells"
)

// Frame is an optional rounded box drawn around the console: the cell
// renderers take it through [LayoutFramed], [RenderTermFramed] and
// tinyconsole's FillFramed and DrawFramed. A nil *Frame means no frame.
type Frame struct {
	// Title is set into the top edge as "─ title ─", cut to fit. Empty draws
	// a plain edge.
	Title string
	// Dim draws everything in the frame, the title and the content too,
	// RoleMuted, with no cursor cell: a console shown that does not take
	// the keys.
	Dim bool
}

// A frame needs room for its edges and for content inside them; smaller
// than this no frame is drawn, so the content is not squeezed out.
const (
	minFrameW = 10
	minFrameH = 5
)

// Inner returns the size of the area inside a frame drawn in w×h cells: w-2
// by h-2, or w×h itself when f is nil or w×h is too small to frame (under
// 10 columns or 5 rows).
func (f *Frame) Inner(w, h int) (iw, ih int) {
	if f == nil || w < minFrameW || h < minFrameH {
		return w, h
	}
	return w - 2, h - 2
}

// LayoutFramed lays s out as exactly h rows of at most w display cells, like
// [Layout], inside the box of f: rounded corners ╭ ╮ ╰ ╯ with ─ and │ edges, all
// RoleMuted, and the title (RoleAccent) in the top edge. The content is that
// of Layout for the inner (w-2)×(h-2) cells. A nil f, or a w×h too small to
// frame (see [Frame.Inner]), gives exactly Layout. A Dim frame gives every
// span RoleMuted, the cursor's too, but for the mouse selection's.
func LayoutFramed(s Screen, w, h int, f *Frame) []Line {
	out := layoutFramed(s, w, h, f)
	if f != nil && f.Dim {
		for i, l := range out {
			// A copy: the layout's lines may share spans with s.
			dim := make(Line, len(l))
			for j, sp := range l {
				if sp.Role != RoleSelection { // a selection still shows
					sp.Role = RoleMuted
				}
				dim[j] = sp
			}
			out[i] = dim
		}
	}
	return out
}

func layoutFramed(s Screen, w, h int, f *Frame) []Line {
	iw, ih := f.Inner(w, h)
	if iw == w && ih == h {
		return Layout(s, w, h)
	}
	edge := func(left, right string) Line {
		return Line{{Text: left + strings.Repeat("─", iw) + right, Role: RoleMuted}}
	}
	out := make([]Line, 0, h)
	out = append(out, f.topEdge(iw))
	for _, row := range Layout(s, iw, ih) {
		l := make(Line, 0, len(row)+3)
		l = append(l, Span{Text: "│", Role: RoleMuted})
		l = append(l, row...)
		if pad := iw - cells.Width(cellsOf(row)); pad > 0 {
			l = append(l, Span{Text: strings.Repeat(" ", pad), Role: RoleNormal})
		}
		out = append(out, append(l, Span{Text: "│", Role: RoleMuted}))
	}
	return append(out, edge("╰", "╯"))
}

// topEdge is the frame's top row for iw inner cells: ╭, the title between
// "─ " and " ─" when it fits, then ─ out to ╮.
func (f *Frame) topEdge(iw int) Line {
	title := cells.Truncate(cellsOf(Line{{Text: f.Title, Role: RoleAccent}}), iw-4)
	if len(title) == 0 {
		return Line{{Text: "╭" + strings.Repeat("─", iw) + "╮", Role: RoleMuted}}
	}
	l := Line{{Text: "╭─ ", Role: RoleMuted}}
	l = append(l, lineOfCells(title)...)
	fill := iw - 4 - cells.Width(title)
	return append(l, Span{Text: " ─" + strings.Repeat("─", fill) + "╮", Role: RoleMuted})
}

// RenderTermFramed is [RenderTerm] inside the frame f: exactly h lines of at
// most w cells, the rows of [LayoutFramed]. A nil f gives RenderTerm.
func RenderTermFramed(s Screen, w, h int, t TermTheme, f *Frame) string {
	rows := LayoutFramed(s, w, h, f)
	out := make([]string, len(rows))
	for i, l := range rows {
		out[i] = RenderLine(l, t)
	}
	return strings.Join(out, "\n")
}
