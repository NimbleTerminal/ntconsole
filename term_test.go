// Copyright (c) 2026 Neomantra Corp.

package ntconsole

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

func TestStyleRender(t *testing.T) {
	if got := (Style{}).Render("hi"); got != "hi" {
		t.Errorf("zero Style = %q, want unchanged", got)
	}
	s := Style{Bold: true, FG: Color{Set: true, ANSI256: 75}}
	if got, want := s.Render("hi"), "\x1b[1;38;5;75mhi\x1b[m"; got != want {
		t.Errorf("Bold+FG75 = %q, want %q", got, want)
	}
	all := Style{
		FG: Color{Set: true, ANSI256: 1}, BG: Color{Set: true, ANSI256: 236},
		Bold: true, Faint: true, Reverse: true,
	}
	if got, want := all.Render("x"), "\x1b[1;2;7;38;5;1;48;5;236mx\x1b[m"; got != want {
		t.Errorf("all attrs = %q, want %q", got, want)
	}
	// A Color with Set false is ignored even if ANSI256 is nonzero.
	if got := (Style{FG: Color{ANSI256: 9}}).Render("hi"); got != "hi" {
		t.Errorf("unset color = %q, want unchanged", got)
	}
	// FG index 0 (black) is a real color when Set.
	if got, want := (Style{FG: Color{Set: true}}).Render("z"), "\x1b[38;5;0mz\x1b[m"; got != want {
		t.Errorf("FG 0 = %q, want %q", got, want)
	}
}

func TestRoleOrderMatchesTinyBubbles(t *testing.T) {
	if RoleNormal != 0 || RoleAccent != 1 || RoleSelected != 2 || RoleMuted != 3 {
		t.Errorf("TinyBubbles-aligned roles: %d %d %d %d", RoleNormal, RoleAccent, RoleSelected, RoleMuted)
	}
	if RoleError != 4 || RoleEcho != 5 || RolePrompt != 6 || RoleCursor != 7 || RoleSelection != 8 {
		t.Errorf("console roles: %d %d %d %d %d", RoleError, RoleEcho, RolePrompt, RoleCursor, RoleSelection)
	}
	var th TermTheme
	if len(th) != 9 {
		t.Errorf("TermTheme has %d entries, want 9", len(th))
	}
}

func TestDefaultTermTheme(t *testing.T) {
	th := DefaultTermTheme()
	if th[RoleNormal] != (Style{}) {
		t.Errorf("Normal = %+v, want zero", th[RoleNormal])
	}
	if !th[RoleCursor].Reverse {
		t.Error("Cursor should be reverse")
	}
	if !th[RoleMuted].Faint {
		t.Error("Muted should be faint")
	}
	if c := th[RoleError].FG; !c.Set || c.ANSI256 != 1 {
		t.Errorf("Error FG = %+v, want red (1)", c)
	}
	if c := th[RoleAccent].FG; !c.Set || c.ANSI256 != 75 {
		t.Errorf("Accent FG = %+v, want 75", c)
	}
}

func TestRenderLine(t *testing.T) {
	th := DefaultTermTheme()
	l := Line{{"ab", RoleNormal}, {"!", RoleError}}
	want := "ab" + "\x1b[38;5;1m!\x1b[m"
	if got := RenderLine(l, th); got != want {
		t.Errorf("RenderLine = %q, want %q", got, want)
	}
	if got := RenderLine(nil, th); got != "" {
		t.Errorf("RenderLine(nil) = %q", got)
	}
}

func TestLineText(t *testing.T) {
	l := Line{{"ab", RoleNormal}, {"!", RoleError}, {"", RoleMuted}, {"cd", RoleAccent}}
	if got := l.Text(); got != "ab!cd" {
		t.Errorf("Text = %q", got)
	}
	if got := Line(nil).Text(); got != "" {
		t.Errorf("nil Text = %q", got)
	}
}

// plain is a theme with no styling, so output is plain text.
var plain TermTheme

func rows(out string) []string { return strings.Split(out, "\n") }

func TestRenderTermHeight(t *testing.T) {
	h := newHarness(t, Options{Slash: true, LogMax: 200})
	for i := 0; i < 40; i++ {
		h.Log.Add(KindOutput, fmt.Sprintf("line %d %s", i, strings.Repeat("word ", i%9)))
	}
	h.Log.Add(KindOutput, "wide "+strings.Repeat("\u6f22\u5b57", 30))
	for _, listOpen := range []bool{false, true} {
		h.Editor.SetValue("/load ")
		h.Update(Key{Code: KeyEsc})
		if listOpen {
			h.Update(Key{Code: KeyTab})
			h.Update(Key{Code: KeyTab})
			if h.Screen().List == nil {
				t.Fatal("list not open")
			}
		}
		for _, scrolled := range []bool{false, true} {
			if scrolled {
				h.Log.Scroll(Key{Code: KeyPgUp}, 5)
			}
			for height := 2; height <= 12; height++ {
				for _, w := range []int{1, 2, 7, 40} {
					out := RenderTerm(h.Screen(), w, height, DefaultTermTheme())
					got := rows(out)
					if len(got) != height {
						t.Fatalf("list=%v h=%d w=%d: %d lines", listOpen, height, w, len(got))
					}
					for i, r := range got {
						if cw := ansi.StringWidth(r); cw > w {
							t.Errorf("list=%v h=%d w=%d row %d: width %d: %q", listOpen, height, w, i, cw, r)
						}
					}
				}
			}
		}
	}
	if got := RenderTerm(Screen{}, 10, 0, plain); got != "" {
		t.Errorf("h=0: %q", got)
	}
	if got := rows(RenderTerm(Screen{}, 0, 3, plain)); len(got) != 3 {
		t.Errorf("w=0: %q", got)
	}
}

func TestRenderTermPromptScroll(t *testing.T) {
	text := "0123456789abcdefghij0123456789"
	s := Screen{Prompt: Line{{Text: text, Role: RoleNormal}}, Cursor: len(text)}
	out := rows(RenderTerm(s, 10, 3, DefaultTermTheme()))
	if len(out) != 3 {
		t.Fatalf("%d rows", len(out))
	}
	if want := "123456789\x1b[7m \x1b[m"; out[2] != want {
		t.Errorf("prompt row = %q, want %q", out[2], want)
	}
	// Cursor at the start shows the head.
	s.Cursor = 0
	if got := ansi.Strip(rows(RenderTerm(s, 10, 1, DefaultTermTheme()))[0]); got != "0123456789" {
		t.Errorf("head = %q", got)
	}
	// Cursor mid-text is drawn with the cursor role on its own cell.
	s = Screen{Prompt: Line{{Text: "abc", Role: RoleNormal}}, Cursor: 1}
	if got, want := RenderTerm(s, 10, 1, DefaultTermTheme()), "a\x1b[7mb\x1b[mc"; got != want {
		t.Errorf("mid cursor = %q, want %q", got, want)
	}
	// The prompt prefix keeps its role.
	s = Screen{Prompt: Line{{Text: "> ", Role: RolePrompt}, {Text: "x", Role: RoleNormal}}, Cursor: 3}
	if got := RenderTerm(s, 10, 1, DefaultTermTheme()); !strings.HasPrefix(got, DefaultTermTheme()[RolePrompt].Render("> ")) {
		t.Errorf("prompt role lost: %q", got)
	}
}

func TestRenderTermPromptWide(t *testing.T) {
	// "\u6f22" is two cells wide. With the cursor at the end the window is the
	// cursor cell plus the widest suffix that fits; a wide grapheme at the cut
	// is dropped whole, never halved.
	text := "abc\u6f22def"
	s := Screen{Prompt: Line{{Text: text, Role: RoleNormal}}, Cursor: len(text)}
	if got := rows(RenderTerm(s, 5, 1, plain))[0]; got != "def " {
		t.Errorf("w=5: %q", got)
	}
	if got := rows(RenderTerm(s, 6, 1, plain))[0]; got != "\u6f22def " {
		t.Errorf("w=6: %q", got)
	}
	// Every width, every cursor position: no row is too wide, and a row
	// never starts or ends inside a grapheme.
	wide := "a\u6f22b\u5b57c\U0001F44D\U0001F3FDd\u6f22\u6f22e"
	for w := 1; w <= 14; w++ {
		for cur := 0; cur <= len(wide); cur++ {
			if cur < len(wide) && cur > 0 && !isBoundary(wide, cur) {
				continue
			}
			s := Screen{Prompt: Line{{Text: wide, Role: RoleNormal}}, Cursor: cur}
			row := ansi.Strip(rows(RenderTerm(s, w, 1, DefaultTermTheme()))[0])
			if cw := ansi.StringWidth(row); cw > w {
				t.Fatalf("w=%d cur=%d: width %d %q", w, cur, cw, row)
			}
			body := strings.TrimSuffix(row, " ")
			if body != "" && !strings.Contains(wide, body) {
				t.Fatalf("w=%d cur=%d: %q is not a piece of the text", w, cur, row)
			}
			if cur < len(wide) && w >= 2 && row == "" {
				t.Fatalf("w=%d cur=%d: empty row", w, cur)
			}
		}
	}
}

// isBoundary reports whether byte offset n of s starts a grapheme.
func isBoundary(s string, n int) bool {
	for off := 0; off < len(s); {
		if off == n {
			return true
		}
		g, _ := ansi.FirstGraphemeCluster(s[off:], ansi.GraphemeWidth)
		off += len(g)
	}
	return n == len(s)
}

func TestRenderTermZeroWidthCursor(t *testing.T) {
	// A zero-width grapheme under the cursor still shows a cursor cell.
	s := Screen{Prompt: Line{{Text: "a\u200bb", Role: RoleNormal}}, Cursor: 1}
	got := RenderTerm(s, 10, 1, DefaultTermTheme())
	if want := "a" + DefaultTermTheme()[RoleCursor].Render(" ") + "b"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestRenderTermWrap(t *testing.T) {
	log := func(texts ...string) []Line {
		var ls []Line
		for _, x := range texts {
			ls = append(ls, Line{{Text: x, Role: RoleNormal}})
		}
		return ls
	}
	prompt := Line{{Text: ">", Role: RolePrompt}}
	// Word wrap.
	s := Screen{Log: log("aaaa bbbb cccc dddd"), Following: true, Prompt: prompt, Cursor: 1}
	got := rows(RenderTerm(s, 10, 4, plain))
	if want := []string{"", "aaaa bbbb", "cccc dddd", "> "}; strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("word wrap = %q, want %q", got, want)
	}
	// A word longer than the row is hard-wrapped.
	s.Log = log(strings.Repeat("x", 25))
	got = rows(RenderTerm(s, 10, 4, plain))
	if want := []string{"xxxxxxxxxx", "xxxxxxxxxx", "xxxxx", "> "}; strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("hard wrap = %q, want %q", got, want)
	}
	// Wide graphemes wrap by display width.
	s.Log = log(strings.Repeat("\u6f22", 7))
	got = rows(RenderTerm(s, 9, 4, plain))
	if got[1] != strings.Repeat("\u6f22", 4) || got[2] != strings.Repeat("\u6f22", 3) {
		t.Errorf("wide wrap = %q", got)
	}
	// A zero-width word before the break leaves too little room to carry the
	// tail over: no row may exceed the width.
	for _, w := range []int{2, 3, 4, 5} {
		s.Log = log("\u200b \u6f22\u6f22\u6f22", "\u200b\u200b a\u6f22\u6f22\u6f22 \u6f22")
		for i, r := range rows(RenderTerm(s, w, 8, plain)) {
			if cw := ansi.StringWidth(r); cw > w {
				t.Errorf("w=%d row %d: width %d: %q", w, i, cw, r)
			}
		}
	}
	s.Log = log("\u200b \u6f22\u6f22\u6f22")
	got = rows(RenderTerm(s, 3, 5, plain))
	if want := []string{"", "\u6f22", "\u6f22", "\u6f22", "> "}; strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("zero-width wrap = %q, want %q", got, want)
	}
	// Older lines are cut off at the top; the newest sit just above the prompt.
	s.Log = log("one", "two", "three", "four")
	got = rows(RenderTerm(s, 10, 3, plain))
	if want := []string{"three", "four", "> "}; strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("bottom up = %q", got)
	}
	// Roles survive wrapping.
	s.Log = []Line{{{Text: "ab ", Role: RoleNormal}, {Text: "cdefgh", Role: RoleError}}}
	got = rows(RenderTerm(s, 5, 4, DefaultTermTheme()))
	errStyle := DefaultTermTheme()[RoleError]
	if want := []string{"ab", errStyle.Render("cdefg"), errStyle.Render("h"), DefaultTermTheme()[RolePrompt].Render(">") + DefaultTermTheme()[RoleCursor].Render(" ")}; strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("role wrap = %q, want %q", got, want)
	}
}

func TestRenderTermMoreBelow(t *testing.T) {
	log := []Line{{{Text: "one", Role: RoleNormal}}, {{Text: "two", Role: RoleNormal}}, {{Text: "three", Role: RoleNormal}}}
	prompt := Line{{Text: ">", Role: RolePrompt}}
	s := Screen{Log: log, Following: true, Prompt: prompt, Cursor: 1}
	if out := RenderTerm(s, 30, 5, plain); strings.Contains(out, "more below") {
		t.Errorf("marker while following: %q", out)
	}
	s.Following = false
	got := rows(RenderTerm(s, 30, 5, plain))
	if len(got) != 5 || !strings.Contains(got[3], "more below") || got[4] != "> " {
		t.Errorf("not following: %q", got)
	}
	if got[2] != "three" {
		t.Errorf("log above marker = %q", got)
	}
	// With no room for the log there is no marker either.
	if out := RenderTerm(s, 30, 1, plain); out != "> " {
		t.Errorf("h=1: %q", out)
	}
}

func TestRenderTermList(t *testing.T) {
	lst := &List{Items: []Candidate{{Text: "nightly", Note: "fresh"}, {Text: "standard"}}, Height: 6}
	s := Screen{List: lst.Lines(), Prompt: Line{{Text: ">", Role: RolePrompt}}, Cursor: 1, Following: true}
	got := rows(RenderTerm(s, 20, 4, plain))
	if want := "nightly        fresh"; got[1] != want {
		t.Errorf("note row = %q, want %q", got[1], want)
	}
	if got[2] != "standard" {
		t.Errorf("plain row = %q", got[2])
	}
	// A narrow screen truncates label and note, never overflowing.
	got = rows(RenderTerm(s, 10, 4, plain))
	for _, r := range got {
		if ansi.StringWidth(r) > 10 {
			t.Errorf("row too wide: %q", r)
		}
	}
	if got[1] != "nightly  f" {
		t.Errorf("narrow note row = %q", got[1])
	}
	// At most six list rows.
	var many []Candidate
	for i := 0; i < 20; i++ {
		many = append(many, Candidate{Text: fmt.Sprint("item", i)})
	}
	s.List = (&List{Items: many}).Lines() // Height 0 shows all 20
	got = rows(RenderTerm(s, 20, 12, plain))
	if got[len(got)-1] != "> " || got[len(got)-2] != "item5" || got[len(got)-7] != "item0" || got[len(got)-8] != "" {
		t.Errorf("list cap = %q", got)
	}
}

func TestLayoutRows(t *testing.T) {
	s := Screen{
		Log:       []Line{{{Text: "one", Role: RoleNormal}}, {{Text: "two", Role: RoleError}}},
		Following: true,
		Prompt:    Line{{Text: "> x", Role: RolePrompt}},
		Cursor:    3,
	}
	rows := Layout(s, 10, 4)
	if len(rows) != 4 {
		t.Fatalf("Layout rows = %d, want 4", len(rows))
	}
	want := []string{"", "one", "two", "> x "}
	for i, r := range rows {
		if r.Text() != want[i] {
			t.Errorf("row %d = %q, want %q", i, r.Text(), want[i])
		}
	}
	if last := rows[3][len(rows[3])-1]; last.Role != RoleCursor {
		t.Errorf("prompt's last span = %+v, want the cursor", last)
	}
	if got := Layout(s, 10, 0); got != nil {
		t.Errorf("Layout h=0 = %v, want nil", got)
	}
	if got := Layout(s, 0, 3); len(got) != 3 || got[2].Text() != "" {
		t.Errorf("Layout w=0 = %v, want 3 empty rows", got)
	}
}

// menuHarness is a harness with n extra commands and the slash menu open on
// "/", over a log of numbered lines.
func menuHarness(t *testing.T, extra int) *modelHarness {
	t.Helper()
	h := newHarness(t, Options{Slash: true, LogMax: 200})
	for i := 0; i < extra; i++ {
		err := h.Registry.Register(Command{
			Name: fmt.Sprintf("cmd%02d", i), Summary: "does a thing " + strings.Repeat("x", i),
			Run: func(*Ctx, Invocation) error { return nil },
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	for i := 0; i < 30; i++ {
		h.Log.Add(KindOutput, fmt.Sprintf("log %d", i))
	}
	mType(h.Model, "/")
	if h.Screen().ListTitle == nil {
		t.Fatal("menu not open")
	}
	return h
}

func TestLayoutMenuTitle(t *testing.T) {
	h := menuHarness(t, 0)
	got := Layout(h.Screen(), 80, 10)
	// 3 commands: prompt, 3 rows, title, then the log.
	if got[9].Text() != "> / " || !strings.HasPrefix(got[8].Text(), "/load") || !strings.HasPrefix(got[6].Text(), "/clear") {
		t.Fatalf("rows: %q", got)
	}
	title := got[5]
	if strings.TrimRight(title.Text(), " ") != menuTitle || len(title.Text()) < len(menuTitle) {
		t.Errorf("title row = %q", title.Text())
	}
	if w := ansi.StringWidth(title.Text()); w != 80 {
		t.Errorf("title row width %d, want the full row", w)
	}
	if title[0].Role != RoleAccent {
		t.Errorf("title role %v", title[0].Role)
	}
	if got[4].Text() != "log 29" {
		t.Errorf("the log did not stay above the popup: %q", got[4].Text())
	}

	// Without a title the cap stays six rows.
	s := h.Screen()
	s.ListTitle = nil
	if got := Layout(s, 80, 10); got[5].Text() != "log 29" {
		t.Errorf("no-title layout: %q", got)
	}
}

func TestLayoutMenuCap(t *testing.T) {
	h := menuHarness(t, 20) // 23 commands: the menu shows 11
	got := Layout(h.Screen(), 60, 30)
	if got[16].Text() != "log 29" || !strings.HasPrefix(got[17].Text(), " / commands") || !strings.HasPrefix(got[18].Text(), "/clear") {
		t.Errorf("popup is not title + 11 rows: %q", got[15:])
	}
	for i := 0; i < 14; i++ {
		mPress(h.Model, KeyDown, 0)
	}
	// However short the screen, the highlight stays in view.
	for height := 2; height <= 14; height++ {
		rows := Layout(h.Screen(), 60, height)
		sel := false
		for _, r := range rows[:height-1] {
			if len(r) > 0 && r[0].Role == RoleSelected {
				sel = true
			}
		}
		if !sel {
			t.Errorf("h=%d: highlight scrolled out of view: %q", height, rows)
		}
		if rows[height-1].Text() != "> / " {
			t.Errorf("h=%d: prompt row %q", height, rows[height-1].Text())
		}
	}
	// The log shrinks first: at h=6 there is a prompt, a title and 4 rows.
	rows := Layout(h.Screen(), 60, 6)
	if !strings.HasPrefix(rows[0].Text(), " / commands") {
		t.Errorf("h=6 first row %q", rows[0].Text())
	}
}

func TestRenderTermMenuHeight(t *testing.T) {
	for _, extra := range []int{0, 20} {
		h := menuHarness(t, extra)
		for _, scrolled := range []bool{false, true} {
			if scrolled {
				h.Log.Scroll(Key{Code: KeyPgUp}, 5)
			}
			for _, no := range []bool{false, true} {
				if no {
					mType(h.Model, "zzz") // no matching commands
				}
				for height := 1; height <= 16; height++ {
					for _, w := range []int{1, 2, 7, 24, 80} {
						got := rows(RenderTerm(h.Screen(), w, height, DefaultTermTheme()))
						if len(got) != height {
							t.Fatalf("h=%d w=%d: %d lines", height, w, len(got))
						}
						for i, r := range got {
							if cw := ansi.StringWidth(r); cw > w {
								t.Errorf("h=%d w=%d row %d: width %d: %q", height, w, i, cw, r)
							}
						}
					}
				}
			}
		}
	}
}

// A line break in text from the host, such as a completion's note, is not
// drawn: \r\n is one grapheme, of two control characters.
func TestLayoutDropsLineBreaks(t *testing.T) {
	s := Screen{Following: true, List: []Line{{{Text: "a\r\nb\nc\rd"}}}, Prompt: Line{{Text: "> "}}}
	if got, want := RenderTerm(s, 20, 3, TermTheme{}), "\nabcd\n> "; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// A byte that is not UTF-8 is drawn as U+FFFD in a cell of its own: it does
// not take the character after it, a control character included, with it.
func TestLayoutOfInvalidUTF8(t *testing.T) {
	s := Screen{Following: true, Log: []Line{{{Text: "\xc3 a\xe6\x1b[31m\xf0\x9f"}}}, Prompt: Line{{Text: "\xe6\x11"}}, Cursor: 9}
	if got, want := RenderTerm(s, 20, 2, TermTheme{}), "\uFFFD a\uFFFD[31m\uFFFD\uFFFD\n\uFFFD "; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// A zero-width character with no character to join (it starts the line, or
// follows a control character) is not drawn: it would join the frame's edge,
// or turn the character before it into a wider one.
func TestLayoutDropsLoneZeroWidths(t *testing.T) {
	s := Screen{Following: true, Log: []Line{{{Text: "\u0301ab☺\x01\ufe0fc\u202ed e\u0301"}}}, Prompt: Line{{Text: "> "}}}
	if got, want := RenderTerm(s, 20, 2, TermTheme{}), "ab☺cd e\u0301\n> "; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// Marks after a byte that is not UTF-8 have no character to join. Drawn, they
// would join the \ufffd that stands for the byte, and a frame's row be too wide.
func TestLooseMarksAfterInvalidByte(t *testing.T) {
	m, err := New(Options{Prompt: "> "})
	if err != nil {
		t.Fatal(err)
	}
	m.Update(Key{Paste: true, Text: "\xba\ufe0f\ufe0f"})
	rows := LayoutFramed(m.Screen(), 12, 5, &Frame{Title: "x"})
	if got := rows[3].Text(); got != "│> \ufffd       │" {
		t.Errorf("the prompt's row is %+q", got)
	}
	checkRows(t, rows, 12, 5)
}

func TestLayoutQuestion(t *testing.T) {
	line := func(text string) Line { return Line{{Text: text}} }
	s := Screen{
		Following: true, Log: []Line{line("one"), line("two")}, List: []Line{line("a list")}, ListTitle: line("a title"),
		Question: []Line{{{Text: "Delete the level?", Role: RoleAccent}}, line("a.txt"), {}, line("b.txt")},
		Prompt:   line("y yes · n no "), Cursor: len("y yes · n no "),
	}
	for _, c := range []struct {
		name      string
		w, h, top int
		want      []string
	}{
		{"it fits, over the list", 20, 6, 0, []string{"two", "Delete the level?", "│ a.txt", "│", "│ b.txt", "y yes · n no"}},
		{"it opens at its start", 20, 4, 0, []string{"Delete the level?", "│ a.txt", "│", "y yes · n no"}},
		{"it stops at its end", 20, 4, 9, []string{"│ a.txt", "│", "│ b.txt", "y yes · n no"}},
		{"it wraps", 13, 7, 0, []string{"two", "Delete the", "  level?", "│ a.txt", "│", "│ b.txt", " yes · n no"}},
		{"no room", 20, 1, 0, []string{"y yes · n no"}},
	} {
		s.questionTop = c.top
		var got []string
		for _, l := range Layout(s, c.w, c.h) {
			got = append(got, strings.TrimRight(l.Text(), " "))
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}
