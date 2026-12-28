// Copyright (c) 2026 Neomantra Corp.

package cells

import (
	"slices"
	"testing"
)

// text joins what is drawn of cs.
func text(cs []Cell) string {
	var out string
	for len(cs) > 0 {
		var t string
		t, _, cs = Run(cs)
		out += t
	}
	return out
}

func TestWrapMarked(t *testing.T) {
	const mark = "⇢ "
	rows := WrapMarked(Append(nil, mark+"one two three", 0, 0), len(mark), 8)
	var got []string
	for i, row := range rows {
		got = append(got, text(row))
		if w := Width(row); w > 8 {
			t.Errorf("row %d is %d cells wide", i, w)
		}
		if row[0].Rep != (i > 0) || row[1].Rep != (i > 0) || row[2].Rep {
			t.Errorf("row %d: only the mark, and only from the second row on, is drawn again: %+v", i, row)
		}
		if s := SkipRep(row); i > 0 && s[0].G != row[2].G {
			t.Errorf("row %d without its mark starts with %q", i, s[0].G)
		}
	}
	if want := []string{"⇢ one", "⇢ two", "⇢ three"}; !slices.Equal(got, want) {
		t.Errorf("rows %q, want %q", got, want)
	}
}

// A byte that is not UTF-8 becomes U+FFFD, and U+FFFD itself keeps what is
// joined to it.
func TestAppendOfRuneError(t *testing.T) {
	for in, want := range map[string]string{
		"\xffa":        "\ufffda",
		"\ufffd\u093e": "\ufffd\u093e",
		"\xff\u093e":   "\ufffd\u093e",
	} {
		if got := text(Append(nil, in, 0, 0)); got != want {
			t.Errorf("%+q is drawn %+q, want %+q", in, got, want)
		}
	}
}

func TestWrapHanging(t *testing.T) {
	for _, c := range []struct {
		text    string
		w, hang int
		want    []string
	}{
		{"one two three", 8, 0, []string{"one two", "three"}},
		{"one two three four", 8, 2, []string{"one two", "three", "four"}},
		{"abcdefghijklm", 6, 2, []string{"abcdef", "ghij", "klm"}},
		{"ab cdefg", 7, 2, []string{"ab", "cdefg"}},
		// What would be carried does not fit a narrower row.
		{"\u200b abcdefgh", 8, 2, []string{" abcdefg", "h"}},
		{"ab 世", 3, 2, []string{"ab "}}, // wider than the rows after the first
	} {
		var got []string
		for _, row := range WrapHanging(Append(nil, c.text, 0, 0), c.w, c.hang) {
			got = append(got, text(row))
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("%q in %d with %d off: %q, want %q", c.text, c.w, c.hang, got, c.want)
		}
	}
}

func TestWordBounds(t *testing.T) {
	for _, tc := range []struct {
		text string
		at   int
		a, b int
	}{
		{"open maps/hall-2.txt now", 7, 5, 20},
		{"open maps/hall-2.txt now", 4, 4, 5},
		{"a(b", 1, 1, 2},
		{"ab", 2, 2, 2}, // past the end: nothing
		{"", 0, 0, 0},
	} {
		if a, b := Word(tc.text, tc.at); a != tc.a || b != tc.b {
			t.Errorf("Word(%q, %d) = %d, %d, want %d, %d", tc.text, tc.at, a, b, tc.a, tc.b)
		}
	}
}

func TestSanitize(t *testing.T) {
	for in, want := range map[string]string{
		"\x1b[31mred\x1b[m\tx\r": "red x",
		"a\xffb":                 "ab",
		"a\xe2\x82b":             "a\uFFFD\uFFFDb",
		"plain":                  "plain",
	} {
		if got := Sanitize(in); got != want {
			t.Errorf("Sanitize(%q) = %q, want %q", in, got, want)
		}
	}
}

// Where Sanitize hides what follows, or leaves what a terminal does not draw or
// draws elsewhere, CleanForeign has the text.
func TestCleanForeign(t *testing.T) {
	for in, want := range map[string]string{
		"plain":                     "plain",
		"\x1b[31mred\x1b[m\tx\r\ny": "red x y",
		"a\x1b]0;title\ab":          "ab",
		"a\x1b]0;title":             "a0;title",
		"a\x9d0;title":              "a0;title",
		"a\x1b[31":                  "a31",
		"a\u202ecba\u2069":          "acba",
		"a\U000e0062\U000e0063":     "a",
		"\u0600a\u0600b\u200b":      "ab",
		"a\xffb":                    "a\uFFFDb",
		"e\u0301 日本 👩‍👩‍👧‍👦": "e\u0301 日本 👩‍👩‍👧‍👦",
	} {
		if got := CleanForeign(in); got != want {
			t.Errorf("CleanForeign(%+q) = %+q, want %+q", in, got, want)
		}
	}
}

func TestOneLine(t *testing.T) {
	if got, want := OneLine("\na\r\n\nb\n"), "a b"; got != want {
		t.Errorf("OneLine = %q, want %q", got, want)
	}
}

// A grapheme with no width has nothing of its own to show, and would join
// the one drawn before it.
func TestRunSkipsZeroWidth(t *testing.T) {
	if got := text(Append(nil, "\u0301a", 0, 0)); got != "a" {
		t.Errorf("drawn %q, want %q", got, "a")
	}
}

// Combining marks with nothing before them to join have no width, the one that
// asks for an emoji included.
func TestLooseMarksHaveNoWidth(t *testing.T) {
	for _, s := range []string{"\ufe0f", "\ufe0f\ufe0f", "\u0358\ufe0f", "\u200d\ufe0f", "\u0301"} {
		if got := Width(Append(nil, s, 0, 0)); got != 0 {
			t.Errorf("%+q is %d cells wide, want 0", s, got)
		}
	}
	for s, want := range map[string]int{"☺\ufe0f": 2, "#\ufe0f\u20e3": 2, "e\u0301": 1, "👩\u200d👦": 2} {
		if got := Width(Append(nil, s, 0, 0)); got != want {
			t.Errorf("%+q is %d cells wide, want %d", s, got, want)
		}
	}
}

func TestRunIsOfOneRole(t *testing.T) {
	cs := Append(Append(nil, "ab", 0, 1), "cd", 2, 3)
	var got []string
	for len(cs) > 0 {
		var t string
		var role uint8
		t, role, cs = Run(cs)
		got = append(got, t+string(rune('0'+role)))
	}
	if want := []string{"ab1", "cd3"}; !slices.Equal(got, want) {
		t.Errorf("runs %q, want %q", got, want)
	}
}

// Fit is Truncate of Append, but reads no more of the text than it needs.
func TestFit(t *testing.T) {
	for _, s := range []string{"", "hello", "日本語 x", "e\u0301\u0301 \u200d x", "a\tb\x1b\xffc", "👩‍👩‍👧‍👦🇺🇸☺\ufe0f"} {
		for w := range 12 {
			got, all := Fit(nil, s, 3, 2, w)
			whole := Append(nil, s, 3, 2)
			want := Truncate(whole, w)
			if all != (len(want) == len(whole)) {
				t.Errorf("Fit(%q, %d) says %v, that it is all of it", s, w, all)
			}
			if !slices.Equal(got, want) {
				t.Errorf("Fit(%q, %d) = %+v, want %+v", s, w, got, want)
			}
		}
	}
	long := string(slices.Repeat([]byte("x"), 1<<20))
	if n := testing.AllocsPerRun(5, func() { Fit(nil, long, 0, 0, 4) }); n > 5 {
		t.Errorf("%v allocations to take four cells of a megabyte", n)
	}
}
