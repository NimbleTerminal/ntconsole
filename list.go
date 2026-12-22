// Copyright (c) 2026 Neomantra Corp.

package ntconsole

// List is a scrolling selection menu over completion candidates. Items is
// the full set; Filter narrows what is shown without touching it. Selected
// indexes the shown items. Height is the number of rows shown at once; a
// Height of zero or less shows every row.
type List struct {
	Items    []Candidate
	Selected int
	Height   int

	prefix string
	top    int  // index of the first visible shown item
	noSel  bool // no row is highlighted (the argument popup's examples)
}

// shown returns the items that match the current filter.
func (l *List) shown() []Candidate {
	if l.prefix == "" {
		return l.Items
	}
	var out []Candidate
	for _, c := range l.Items {
		if hasPrefixFold(c.Text, l.prefix) {
			out = append(out, c)
		}
	}
	return out
}

// window is the number of rows shown for n shown items.
func (l *List) window(n int) int {
	if l.Height <= 0 || l.Height > n {
		return n
	}
	return l.Height
}

// fit clamps Selected into the shown items and scrolls just far enough to
// keep it in view.
func (l *List) fit(n int) {
	if l.Selected >= n {
		l.Selected = n - 1
	}
	if l.Selected < 0 {
		l.Selected = 0
	}
	h := l.window(n)
	if l.Selected < l.top {
		l.top = l.Selected
	}
	if l.Selected >= l.top+h {
		l.top = l.Selected - h + 1
	}
	if l.top > n-h {
		l.top = n - h
	}
	if l.top < 0 {
		l.top = 0
	}
}

// Move shifts the selection by delta, clamped to the shown items, and
// scrolls to keep it in view.
func (l *List) Move(delta int) {
	l.Selected += delta
	l.fit(len(l.shown()))
}

// Filter shows only the items whose Text starts with prefix, ignoring case;
// an empty prefix shows them all. The selection stays on the same item when
// it is still shown, and otherwise goes to the first.
func (l *List) Filter(prefix string) {
	cur, ok := l.Current()
	l.prefix = prefix
	shown := l.shown()
	l.Selected, l.top = 0, 0
	if ok {
		for i, c := range shown {
			if c == cur {
				l.Selected = i
				break
			}
		}
	}
	l.fit(len(shown))
}

// Current returns the selected item, and false when nothing is shown.
func (l *List) Current() (Candidate, bool) {
	shown := l.shown()
	if len(shown) == 0 {
		return Candidate{}, false
	}
	l.fit(len(shown))
	return shown[l.Selected], true
}

// Lines returns the visible rows. Each is the item's Display (or Text) in
// RoleNormal (RoleMuted for an Example), or RoleSelected for the selected
// row, then, when the item has
// a Note, a separator span and the Note in RoleMuted. Renderers align and
// truncate.
func (l *List) Lines() []Line {
	shown := l.shown()
	l.fit(len(shown))
	h := l.window(len(shown))
	lines := make([]Line, 0, h)
	for i := l.top; i < l.top+h; i++ {
		c := shown[i]
		role := RoleNormal
		if c.Example {
			role = RoleMuted
		}
		if i == l.Selected && !l.noSel {
			role = RoleSelected
		}
		label := c.Display
		if label == "" {
			label = c.Text
		}
		line := Line{{Text: label, Role: role}}
		if c.Note != "" {
			line = append(line, Span{Text: "  ", Role: role}, Span{Text: c.Note, Role: RoleMuted})
		}
		lines = append(lines, line)
	}
	return lines
}
