// Copyright (c) 2026 Neomantra Corp.

package ntconsole

import (
	"strconv"
	"testing"
)

func numbered(n int) []Candidate {
	var out []Candidate
	for i := 0; i < n; i++ {
		out = append(out, Candidate{Text: "item" + strconv.Itoa(i)})
	}
	return out
}

func selectedRows(lines []Line) []int {
	var out []int
	for i, l := range lines {
		if l[0].Role == RoleSelected {
			out = append(out, i)
		}
	}
	return out
}

func TestListScrollAndFilter(t *testing.T) {
	l := &List{Items: numbered(10), Height: 3}
	l.Move(5)
	if l.Selected != 5 {
		t.Fatalf("Selected = %d, want 5", l.Selected)
	}
	lines := l.Lines()
	if len(lines) != 3 {
		t.Fatalf("got %d rows, want 3", len(lines))
	}
	// Window is items 3..5, selected is the last row.
	if lines[0].Text() != "item3" || lines[2].Text() != "item5" {
		t.Errorf("window = %q..%q", lines[0].Text(), lines[2].Text())
	}
	if got := selectedRows(lines); len(got) != 1 || got[0] != 2 {
		t.Errorf("selected rows = %v, want [2]", got)
	}
	if c, ok := l.Current(); !ok || c.Text != "item5" {
		t.Errorf("Current = %v, %v", c, ok)
	}

	// Moving back up scrolls only when the selection leaves the window.
	l.Move(-1)
	if lines = l.Lines(); lines[0].Text() != "item3" || selectedRows(lines)[0] != 1 {
		t.Errorf("after Move(-1): %q selected %v", lines[0].Text(), selectedRows(lines))
	}
	l.Move(-2)
	if lines = l.Lines(); lines[0].Text() != "item2" || selectedRows(lines)[0] != 0 {
		t.Errorf("after Move(-2): %q selected %v", lines[0].Text(), selectedRows(lines))
	}

	// Clamping.
	l.Move(-100)
	if l.Selected != 0 {
		t.Errorf("Selected = %d, want 0", l.Selected)
	}
	l.Move(100)
	if l.Selected != 9 {
		t.Errorf("Selected = %d, want 9", l.Selected)
	}

	// Filter narrows; selection kept when still visible, else reset.
	l = &List{Items: []Candidate{{Text: "apple"}, {Text: "Apricot"}, {Text: "banana"}, {Text: "avocado"}}, Height: 3}
	l.Move(1) // Apricot
	l.Filter("ap")
	if c, ok := l.Current(); !ok || c.Text != "Apricot" {
		t.Errorf("after Filter(ap): %v, %v", c, ok)
	}
	if lines = l.Lines(); len(lines) != 2 || lines[0].Text() != "apple" || selectedRows(lines)[0] != 1 {
		t.Errorf("filtered rows: %v", lines)
	}
	l.Filter("av")
	if c, ok := l.Current(); !ok || c.Text != "avocado" {
		t.Errorf("after Filter(av): %v, %v", c, ok)
	}
	l.Filter("zzz")
	if _, ok := l.Current(); ok || len(l.Lines()) != 0 {
		t.Error("empty filter result should have no current and no rows")
	}
	l.Move(3) // harmless on empty
	l.Filter("")
	if len(l.Items) != 4 || len(l.Lines()) != 3 {
		t.Errorf("Filter(\"\") should restore all items: %d items, %d rows", len(l.Items), len(l.Lines()))
	}
}

func TestListLinesRoles(t *testing.T) {
	l := &List{
		Items:  []Candidate{{Text: "load", Display: "load <name>", Note: "load a document"}, {Text: "quit"}},
		Height: 5,
	}
	lines := l.Lines()
	if len(lines) != 2 {
		t.Fatalf("got %d rows", len(lines))
	}
	first := lines[0]
	if len(first) != 3 || first[0].Text != "load <name>" || first[0].Role != RoleSelected {
		t.Errorf("first row = %+v", first)
	}
	if first[1].Text == "" || first[2].Text != "load a document" || first[2].Role != RoleMuted {
		t.Errorf("first row note = %+v", first)
	}
	second := lines[1]
	if len(second) != 1 || second[0].Text != "quit" || second[0].Role != RoleNormal {
		t.Errorf("second row = %+v", second)
	}
	if got := (&List{Items: numbered(3)}).Lines(); len(got) != 3 {
		t.Errorf("Height 0 should show all rows, got %d", len(got))
	}
}

func TestListExampleRowsAreMuted(t *testing.T) {
	l := &List{Items: []Candidate{{Text: "a"}, {Text: "40%", Example: true}}}
	lines := l.Lines()
	if lines[0][0].Role != RoleSelected || lines[1][0].Role != RoleMuted {
		t.Errorf("roles %v %v", lines[0][0].Role, lines[1][0].Role)
	}
	l.Move(1)
	if got := l.Lines()[1][0].Role; got != RoleSelected {
		t.Errorf("selected example role %v", got)
	}
}
