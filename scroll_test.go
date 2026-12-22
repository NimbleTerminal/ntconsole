// Copyright (c) 2026 Neomantra Corp.

package ntconsole

import (
	"fmt"
	"io"
	"math/rand"
	"slices"
	"strings"
	"testing"
)

// newScrollRig is a console of w×h cells in frame f that has been told so.
func newScrollRig(t *testing.T, w, h int, f *Frame, lines ...string) *selRig {
	t.Helper()
	r := newSelRig(t, w, h, f, lines...)
	r.m.SetSize(w, h, f)
	return r
}

// logRowsOf returns the rows of log text on the screen as drawn, top first,
// and whether the "more below" marker is under them.
func (r *selRig) logRowsOf() (rows []string, marker bool) {
	r.t.Helper()
	s := r.m.Screen()
	w, h := r.f.Inner(r.w, r.h)
	out, src := layoutRows(s, w, h)
	for i, l := range out {
		if src[i].line >= 0 {
			rows = append(rows, l.Text())
		} else if l.Text() != "" && strings.HasPrefix(moreBelow, l.Text()) {
			marker = true
		}
	}
	return rows, marker
}

// allRows is every row the log wraps onto at width w, oldest first.
func (r *selRig) allRows(w int) []string {
	var out []string
	for _, ln := range r.m.Log.order() {
		for _, row := range wrapMarked(cellsOf(Line{{Text: ln.text}}), ln.mark, w) {
			out = append(out, lineOfCells(row).Text())
		}
	}
	return out
}

func (r *selRig) wantRows(what string, want ...string) {
	r.t.Helper()
	got, _ := r.logRowsOf()
	if !slices.Equal(got, want) {
		r.t.Fatalf("%s: rows %q, want %q\n%s", what, got, want, r.dump())
	}
}

func numberedLines(n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = fmt.Sprintf("line %02d", i)
	}
	return out
}

// words is one line of n numbered words, each "wNN".
func words(n int) string {
	out := make([]string, n)
	for i := range out {
		out[i] = fmt.Sprintf("w%02d", i)
	}
	return strings.Join(out, " ")
}

// A line that wraps onto more rows than the console has can be read whole.
func TestScrollReadsALineTallerThanTheView(t *testing.T) {
	r := newScrollRig(t, 24, 6, nil, "before", words(60), "after")
	seen := map[string]bool{}
	for range 30 {
		rows, _ := r.logRowsOf()
		for _, w := range strings.Fields(strings.Join(rows, " ")) {
			seen[w] = true
		}
		mPress(r.m, KeyUp, ModShift)
	}
	for _, w := range strings.Fields(words(60)) {
		if !seen[w] {
			t.Errorf("%s was never on screen", w)
		}
	}
	r.wantRows("at the top", "before", "w00 w01 w02 w03 w04 w05", "w06 w07 w08 w09 w10 w11", "w12 w13 w14 w15 w16 w17")
}

// Every row of the log is reached by single steps, each of which moves the
// view one row, up to the oldest row and back down to following.
func TestScrollStepsOneRow(t *testing.T) {
	rnd := rand.New(rand.NewSource(1))
	for trial := range 60 {
		w, h := 4+rnd.Intn(30), 3+rnd.Intn(12)
		var f *Frame
		if trial%3 == 0 {
			f = &Frame{Title: "t"}
		}
		r := newSelRig(t, w, h, f)
		for i := range 1 + rnd.Intn(12) {
			text := fmt.Sprintf("%d:", i)
			for range rnd.Intn(25) {
				text += []string{" ab", " 漢字", " ", "     ", "longwordlongword", " é"}[rnd.Intn(6)]
			}
			if rnd.Intn(4) == 0 {
				r.m.Log.AddMarked(KindRemote, "⇢ ", text)
			} else {
				r.m.Log.Add(KindOutput, text)
			}
		}
		r.m.SetSize(w, h, f)
		iw, ih := f.Inner(w, h)
		all := r.allRows(iw)
		full := ih - 1 // the rows of log while following
		at := max(0, len(all)-full)
		check := func(what string) {
			t.Helper()
			got, marker := r.logRowsOf()
			want := all[at:]
			if marker {
				want = all[at : at+full-1]
			}
			if !slices.Equal(got, want) || marker != (at < len(all)-full) {
				t.Fatalf("trial %d (%dx%d) %s: rows %q marker %v, want %q", trial, w, h, what, got, marker, want)
			}
		}
		check("following")
		if full < 2 {
			continue // no row left beside the marker
		}
		for range len(all) + 2 {
			mPress(r.m, KeyUp, ModShift)
			at = max(0, at-1)
			check("shift+up")
		}
		for range len(all) + 2 {
			mPress(r.m, KeyDown, ModShift)
			at = min(at+1, max(0, len(all)-full))
			check("shift+down")
		}
	}
}

// Paging leaves no row out, whichever way it goes.
func TestScrollPagesSkipNothing(t *testing.T) {
	var lines []string
	for i := range 40 {
		lines = append(lines, fmt.Sprintf("E%02d %s", i, strings.Repeat("x ", 25)))
	}
	r := newScrollRig(t, 24, 10, nil, lines...)
	for _, key := range []rune{KeyPgUp, KeyPgDown} {
		prev, _ := r.logRowsOf()
		seen := map[string]bool{}
		for range 40 {
			rows, _ := r.logRowsOf()
			for _, row := range rows {
				if strings.HasPrefix(row, "E") {
					seen[row[:3]] = true
				}
			}
			prev = rows
			mPress(r.m, key, 0)
		}
		if len(seen) != 40 {
			t.Errorf("key %d: %d of 40 entries' first rows were on screen (last %q)", key, len(seen), prev)
		}
	}
	if !r.m.Screen().Following {
		t.Error("paging down to the end did not follow")
	}
}

// The oldest page is a full one, and a log that fits does not scroll.
func TestScrollStopsAtTheOldestPage(t *testing.T) {
	r := newScrollRig(t, 24, 7, nil, numberedLines(30)...)
	mPress(r.m, KeyHome, ModCtrl)
	top := []string{"line 00", "line 01", "line 02", "line 03", "line 04"}
	r.wantRows("ctrl+home", top...)
	mPress(r.m, KeyPgUp, 0)
	r.wantRows("pgup at the top", top...)
	mPress(r.m, KeyDown, ModShift)
	r.wantRows("shift+down from the top", "line 01", "line 02", "line 03", "line 04", "line 05")
	mPress(r.m, KeyEnd, ModCtrl)
	if _, marker := r.logRowsOf(); marker || !r.m.Screen().Following {
		t.Error("ctrl+end did not follow")
	}

	for _, n := range []int{0, 1, 6} {
		r = newScrollRig(t, 24, 7, nil, numberedLines(n)...)
		mPress(r.m, KeyPgUp, 0)
		mPress(r.m, KeyHome, ModCtrl)
		r.ev(MouseWheelUp, 1, 1)
		if !r.m.Screen().Following {
			t.Errorf("a log of %d rows in 6 scrolled:\n%s", n, r.dump())
		}
	}
}

// The wheel and a drag past the edge are told the size, so they scroll by
// rows whether or not the host has called SetSize.
func TestScrollWheelByRows(t *testing.T) {
	r := newSelRig(t, 24, 6, nil, words(60))
	r.ev(MouseWheelUp, 1, 1)
	r.wantRows("wheel up", "w12 w13 w14 w15 w16 w17", "w18 w19 w20 w21 w22 w23", "w24 w25 w26 w27 w28 w29", "w30 w31 w32 w33 w34 w35")
	r.ev(MouseWheelDown, 1, 1)
	if !r.m.Screen().Following {
		t.Error("wheel down did not follow again")
	}
	x, y := r.at("w59", 0)
	r.ev(MousePress, x+2, y)
	r.ev(MouseDrag, x+2, -1)
	r.wantRows("drag above", "w24 w25 w26 w27 w28 w29", "w30 w31 w32 w33 w34 w35", "w36 w37 w38 w39 w40 w41", "w42 w43 w44 w45 w46 w47")
}

// A view scrolled back into a line still being written stays on the same
// rows as the line grows and when it ends.
func TestScrollHoldsInAStreamingLine(t *testing.T) {
	r := newScrollRig(t, 24, 6, nil, "before")
	w := r.m.Log.Writer(KindOutput)
	_, _ = io.WriteString(w, words(60))
	mPress(r.m, KeyUp, ModShift)
	mPress(r.m, KeyUp, ModShift)
	held, marker := r.logRowsOf()
	if !marker || held[0] != "w18 w19 w20 w21 w22 w23" {
		t.Fatalf("scrolled to %q, marker %v", held, marker)
	}
	_, _ = io.WriteString(w, strings.Repeat(" more", 30))
	r.wantRows("while it grows", held...)
	_, _ = io.WriteString(w, "\n")
	r.wantRows("when it ends", held...)
	r.m.Log.Add(KindOutput, "next")
	r.wantRows("after the next line", held...)
}

// Rows leaving the top of the log do not leave the view part empty.
func TestScrollEvictionKeepsAFullPage(t *testing.T) {
	m, _ := New(Options{Prompt: "> ", LogMax: 10})
	r := &selRig{t: t, m: m, w: 24, h: 6, now: t0}
	m.SetSize(r.w, r.h, nil)
	for _, l := range numberedLines(10) {
		m.Log.Add(KindOutput, l)
	}
	mPress(m, KeyHome, ModCtrl)
	m.Log.Add(KindOutput, "line 10")
	r.wantRows("after one eviction", "line 01", "line 02", "line 03", "line 04")
	for i := 11; i < 40; i++ {
		m.Log.Add(KindOutput, fmt.Sprintf("line %02d", i))
	}
	r.wantRows("after them all", "line 30", "line 31", "line 32", "line 33")
}

// Resizing keeps the text at the bottom of a scrolled view, and a view that
// grows at the top of the log fills.
func TestScrollResize(t *testing.T) {
	r := newScrollRig(t, 24, 6, nil, "before", words(60), "after")
	for range 4 {
		mPress(r.m, KeyUp, ModShift)
	}
	rows, _ := r.logRowsOf()
	last := strings.Fields(rows[len(rows)-1])[0]
	resize := func(w, h int) string {
		r.w, r.h = w, h
		r.m.SetSize(w, h, nil)
		rows, _ := r.logRowsOf()
		return rows[len(rows)-1]
	}
	for _, w := range []int{12, 40, 8, 24} {
		if got := resize(w, 6); !strings.Contains(got, last) {
			t.Errorf("width %d: last row %q lost %s", w, got, last)
		}
	}

	r = newScrollRig(t, 24, 6, nil, numberedLines(30)...)
	mPress(r.m, KeyHome, ModCtrl)
	resize(24, 9)
	r.wantRows("taller at the top", numberedLines(7)...)
	resize(24, 60)
	if !r.m.Screen().Following {
		t.Error("a view taller than the log is still scrolled back")
	}
}

// The slash popup takes rows from the log; scrolling counts the rows left.
func TestScrollUnderThePopup(t *testing.T) {
	r := newScrollRig(t, 40, 9, nil, numberedLines(30)...)
	mType(r.m, "/")
	rows, _ := r.logRowsOf()
	n := len(rows)
	mPress(r.m, KeyPgUp, 0)
	rows, _ = r.logRowsOf()
	if len(rows) != n-1 || rows[len(rows)-1] != fmt.Sprintf("line %02d", 30-n-1) {
		t.Fatalf("pgup from %d rows shows %q", n, rows)
	}
	mPress(r.m, KeyHome, ModCtrl)
	mPress(r.m, KeyEsc, 0)
	r.wantRows("popup closed at the top", numberedLines(7)...)
}

// Entering a line shows its output; a line run from elsewhere leaves the
// view where the user put it.
func TestSubmitFollows(t *testing.T) {
	for _, sized := range []bool{false, true} {
		r := newSelRig(t, 24, 6, nil, numberedLines(30)...)
		if sized {
			r.m.SetSize(r.w, r.h, nil)
		}
		mPress(r.m, KeyPgUp, 0)
		held, _ := r.logRowsOf()
		r.m.Run("/help")
		r.wantRows("after a remote line", held...)
		mSubmit(r.m, "/nope")
		if rows, _ := r.logRowsOf(); !r.m.Screen().Following || !strings.Contains(strings.Join(rows, " "), "unknown command") {
			t.Errorf("sized %v: the entered line's output is not shown:\n%s", sized, r.dump())
		}
	}
}
