// Copyright (c) 2026 Neomantra Corp.

package ntconsole

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

func frameScreen() Screen {
	var log []Line
	for i := 0; i < 12; i++ {
		log = append(log, Line{{Text: fmt.Sprintf("log line %d with some text that wraps", i), Role: RoleNormal}})
	}
	return Screen{
		Log:       log,
		Following: true,
		List:      []Line{{{Text: "load", Role: RoleSelected}, {Text: "  ", Role: RoleMuted}, {Text: "file", Role: RoleMuted}}},
		Prompt:    Line{{Text: "> /lo", Role: RolePrompt}},
		Cursor:    5,
	}
}

func TestLayoutFramedInvariants(t *testing.T) {
	f := &Frame{Title: "console"}
	screens := []Screen{frameScreen(), {Prompt: Line{{Text: "漢字漢字漢字漢字漢字漢字", Role: RoleNormal}}, Cursor: 6}, {}}
	for si, s := range screens {
		for w := 0; w <= 40; w++ {
			for h := 0; h <= 20; h++ {
				got := LayoutFramed(s, w, h, f)
				if want := Layout(s, w, h); (w < 10 || h < 5) && !reflect.DeepEqual(got, want) {
					t.Fatalf("screen %d %dx%d: below the thresholds, got %q, want plain Layout %q", si, w, h, got, want)
				}
				if h <= 0 {
					if len(got) != 0 {
						t.Fatalf("%dx%d: %d rows", w, h, len(got))
					}
					continue
				}
				if len(got) != h {
					t.Fatalf("screen %d %dx%d: %d rows, want %d", si, w, h, len(got), h)
				}
				if w < 10 || h < 5 {
					continue
				}
				for y, l := range got {
					if cw := ansi.StringWidth(l.Text()); cw != w {
						t.Fatalf("screen %d %dx%d row %d width %d: %q", si, w, h, y, cw, l.Text())
					}
					first, last := string([]rune(l.Text())[0]), string([]rune(l.Text())[len([]rune(l.Text()))-1])
					wf, wl := "│", "│"
					switch y {
					case 0:
						wf, wl = "╭", "╮"
					case h - 1:
						wf, wl = "╰", "╯"
					}
					if first != wf || last != wl {
						t.Fatalf("screen %d %dx%d row %d edges %q %q: %q", si, w, h, y, first, last, l.Text())
					}
				}
			}
		}
	}
}

func TestLayoutFramedContent(t *testing.T) {
	s := frameScreen()
	got := LayoutFramed(s, 30, 10, &Frame{Title: "console"})
	inner := Layout(s, 28, 8)
	for i, l := range inner {
		row := got[i+1].Text()
		if want := "│" + l.Text() + strings.Repeat(" ", 28-ansi.StringWidth(l.Text())) + "│"; row != want {
			t.Errorf("row %d = %q, want %q", i+1, row, want)
		}
	}
	if p := got[8].Text(); !strings.HasPrefix(p, "│> /lo ") {
		t.Errorf("prompt row %q", p)
	}
	if got[0].Text() != "╭─ console ─"+strings.Repeat("─", 17)+"╮" {
		t.Errorf("top = %q", got[0].Text())
	}
	if got[9].Text() != "╰"+strings.Repeat("─", 28)+"╯" {
		t.Errorf("bottom = %q", got[9].Text())
	}
	// Edges and the rule are muted; the title is accent; the cursor stays a cursor.
	for _, sp := range got[0] {
		want := RoleMuted
		if sp.Text == "console" {
			want = RoleAccent
		}
		if sp.Role != want {
			t.Errorf("top span %q role %v, want %v", sp.Text, sp.Role, want)
		}
	}
	for _, y := range []int{1, 5, 9} {
		if sp := got[y]; sp[0].Role != RoleMuted || sp[len(sp)-1].Role != RoleMuted {
			t.Errorf("row %d side edges not muted: %+v", y, sp)
		}
	}
	cur := false
	for _, sp := range got[8] {
		cur = cur || sp.Role == RoleCursor
	}
	if !cur {
		t.Error("cursor span lost inside the frame")
	}
}

func TestLayoutFramedTitle(t *testing.T) {
	for _, c := range []struct {
		w     int
		title string
		want  string
	}{
		{20, "console", "╭─ console ─" + strings.Repeat("─", 7) + "╮"},
		{13, "console", "╭─ console ─╮"},
		{12, "console", "╭─ consol ─╮"},
		{11, "console", "╭─ conso ─╮"},
		{10, "console", "╭─ cons ─╮"},
		{10, "", "╭────────╮"},
		{20, "", "╭" + strings.Repeat("─", 18) + "╮"},
		{11, "漢字漢", "╭─ 漢字 ──╮"},
		{12, "a\tb", "╭─ a b ─" + "───╮"},
	} {
		got := LayoutFramed(Screen{}, c.w, 5, &Frame{Title: c.title})[0].Text()
		if got != c.want {
			t.Errorf("w=%d %q: top = %q, want %q", c.w, c.title, got, c.want)
		}
		if w := ansi.StringWidth(got); w != c.w {
			t.Errorf("w=%d %q: width %d", c.w, c.title, w)
		}
	}
}

func TestLayoutFramedNil(t *testing.T) {
	s := frameScreen()
	for _, wh := range [][2]int{{30, 10}, {5, 3}, {80, 24}, {10, 5}} {
		if got, want := LayoutFramed(s, wh[0], wh[1], nil), Layout(s, wh[0], wh[1]); !reflect.DeepEqual(got, want) {
			t.Errorf("%v: nil frame differs from Layout", wh)
		}
	}
	theme := DefaultTermTheme()
	if RenderTermFramed(s, 30, 10, theme, nil) != RenderTerm(s, 30, 10, theme) {
		t.Error("RenderTermFramed(nil) != RenderTerm")
	}
}

func TestFrameInner(t *testing.T) {
	f := &Frame{}
	for _, c := range []struct{ w, h, iw, ih int }{
		{80, 24, 78, 22}, {10, 5, 8, 3}, {9, 5, 9, 5}, {10, 4, 10, 4}, {0, 0, 0, 0},
	} {
		if iw, ih := f.Inner(c.w, c.h); iw != c.iw || ih != c.ih {
			t.Errorf("Inner(%d,%d) = %d,%d, want %d,%d", c.w, c.h, iw, ih, c.iw, c.ih)
		}
	}
	if iw, ih := (*Frame)(nil).Inner(80, 24); iw != 80 || ih != 24 {
		t.Errorf("nil Inner = %d,%d", iw, ih)
	}
}

func TestRenderTermFramed(t *testing.T) {
	theme := DefaultTermTheme()
	out := RenderTermFramed(frameScreen(), 30, 10, theme, &Frame{Title: "console"})
	lines := strings.Split(out, "\n")
	if len(lines) != 10 {
		t.Fatalf("%d lines", len(lines))
	}
	for i, l := range lines {
		if w := ansi.StringWidth(l); w != 30 {
			t.Errorf("line %d width %d", i, w)
		}
	}
	if !strings.HasPrefix(ansi.Strip(lines[0]), "╭─ console ") || !strings.HasPrefix(ansi.Strip(lines[9]), "╰") {
		t.Errorf("edges: %q ... %q", lines[0], lines[9])
	}
	if !strings.Contains(lines[0], "\x1b[2m╭") { // muted is faint
		t.Errorf("top edge unstyled: %q", lines[0])
	}
}

// A dim frame draws the same cells, every span muted: the title, the
// content and the cursor (no cell is RoleCursor).
func TestLayoutFramedDim(t *testing.T) {
	s := frameScreen()
	for _, wh := range [][2]int{{30, 10}, {5, 3}} {
		lit := LayoutFramed(s, wh[0], wh[1], &Frame{Title: "console"})
		dim := LayoutFramed(s, wh[0], wh[1], &Frame{Title: "console", Dim: true})
		if len(lit) != len(dim) {
			t.Fatalf("%v: %d rows dim, %d lit", wh, len(dim), len(lit))
		}
		cursor := false
		for i := range lit {
			if lit[i].Text() != dim[i].Text() {
				t.Errorf("%v row %d: dim %q, lit %q", wh, i, dim[i].Text(), lit[i].Text())
			}
			for _, sp := range lit[i] {
				cursor = cursor || sp.Role == RoleCursor
			}
			for _, sp := range dim[i] {
				if sp.Role != RoleMuted {
					t.Errorf("%v row %d: span %q is role %v", wh, i, sp.Text, sp.Role)
				}
			}
		}
		if !cursor {
			t.Errorf("%v: the lit layout has no cursor cell; the test proves nothing", wh)
		}
	}
	if !reflect.DeepEqual(s, frameScreen()) {
		t.Error("a dim layout changed the screen")
	}
}
