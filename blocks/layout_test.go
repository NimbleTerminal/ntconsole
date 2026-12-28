// Copyright (c) 2026 Neomantra Corp.

package blocks

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"
	"unicode"

	"github.com/charmbracelet/x/ansi"

	"nimbleterminal.dev/ntconsole"
	"nimbleterminal.dev/ntconsole/internal/cells"
)

// hostile are texts from outside: control sequences, wide, combining and
// zero-width characters, and bytes that are not UTF-8.
var hostile = []string{
	"", " ", "hello, world", "a\tb\r\nc\n\nd\n", "\x1b[31mred\x1b[m\x1b]0;title\a", "\u009b31mred",
	"\x9b31m\x80", "日本語 テキスト", "e\u0301\u0301 \u200d \ufe0f", "👩‍👩‍👧‍👦🇺🇸☺\ufe0f", "\xff\xfe\xc3", "a\xc3 b\xe6\x11", "\u2028\u202e\u200b",
}

func viewOf(f *Feed, d Detail, w int) view {
	return view{feed: f, detail: d, w: w, cache: &rowCache{}}
}

func rowText(r row) string {
	var out string
	for cs := r.cells; len(cs) > 0; {
		var t string
		t, _, cs = cells.Run(cs)
		out += t
	}
	return out
}

// walk returns every place shown, in order.
func walk(t *testing.T, v view) []place {
	t.Helper()
	var ps []place
	for p, ok := v.first(); ok; p, ok = v.next(p) {
		if n := len(ps); n > 0 && !ps[n-1].less(p) {
			t.Fatalf("%v comes after %v", p, ps[n-1])
		}
		ps = append(ps, p)
	}
	return ps
}

// draw is the text of every row, without trailing spaces.
func draw(t *testing.T, v view) string {
	t.Helper()
	var out []string
	for _, p := range walk(t, v) {
		for i := range v.count(p) {
			out = append(out, strings.TrimRight(rowText(v.row(p, i)), " "))
		}
	}
	return strings.Join(out, "\n")
}

func wantDraw(t *testing.T, v view, want string) {
	t.Helper()
	if got := draw(t, v); got != want {
		t.Errorf("drawn at %v:\n%s\nwant:\n%s", v.detail, got, want)
	}
}

// sample is a line entered and three steps: one that is done, one that
// failed and is open, and one that is running.
func sample(t *testing.T) (*Feed, []*Block) {
	f := quietFeed(0)
	return f, fillSample(t, f)
}

func fillSample(t *testing.T, f *Feed) []*Block {
	f.logged(entry(t, ntconsole.KindEcho, "> /build all"))
	return fillSampleBlocks(f)
}

func fillSampleBlocks(f *Feed) []*Block {
	fetch := f.Add(Info{Title: "fetch sprites", Note: "0.4 s", State: Done})
	maps := f.Add(Info{Title: "compile maps", Note: "2.1 s", State: Failed, Open: true})
	pack := f.Add(Info{Title: "pack sounds", Note: "61%", State: Running})
	fmt.Fprintln(fetch, "hidden")
	fmt.Fprintln(maps, "hall-2.txt:14: no way out of the room")
	fmt.Fprintln(pack, "hidden")
	return []*Block{fetch, maps, pack}
}

const sampleNormal = `> /build all
▸ ✓ fetch sprites          0.4 s
▾ ✗ compile maps           2.1 s
  hall-2.txt:14: no way out of
  the room
▸ … pack sounds              61%`

func TestDrawNormal(t *testing.T) {
	f, _ := sample(t)
	wantDraw(t, viewOf(f, Normal, 32), sampleNormal)
}

func TestDrawSummary(t *testing.T) {
	f, bs := sample(t)
	v := viewOf(f, Summary, 32)
	wantDraw(t, v, "> /build all\n▸ … fetch sprites, co…  1 failed")
	bs[0].run.open = true
	_, rest, _ := strings.Cut(sampleNormal, "\n")
	wantDraw(t, v, "> /build all\n▾ … fetch sprites, co…  1 failed\n"+rest)
	bs[0].run.open = false
	setState(bs[1], Done)
	wantDraw(t, v, "> /build all\n▸ … fetch sprites, compile maps…")
}

func TestDrawVerbose(t *testing.T) {
	f, _ := sample(t)
	wantDraw(t, viewOf(f, Verbose, 32), `> /build all
▾ ✓ fetch sprites          0.4 s
  hidden
▾ ✗ compile maps           2.1 s
  hall-2.txt:14: no way out of
  the room
▾ … pack sounds              61%
  hidden`)
}

func TestMarks(t *testing.T) {
	const normal, accent, muted, bad = uint8(ntconsole.RoleNormal), uint8(ntconsole.RoleAccent), uint8(ntconsole.RoleMuted), uint8(ntconsole.RoleError)
	for _, tc := range []struct {
		info  Info
		text  string
		want  string
		roles []uint8 // of the marks
	}{
		{Info{Title: "fetch", State: Done}, "", "  ✓ fetch", []uint8{muted, muted}},
		{Info{Title: "quests"}, "x", "▸ quests", []uint8{muted}},
		{Info{Title: "tips"}, "", "  tips", []uint8{muted}},
		{Info{Title: "pack", State: Running}, "x", "▸ … pack", []uint8{muted, accent}},
		{Info{Title: "maps", State: Failed, Open: true}, "x", "▾ ✗ maps", []uint8{muted, bad}},
		{Info{Title: "test", State: Skipped}, "x", "▸ – test", []uint8{muted, muted}},
	} {
		f := quietFeed(0)
		b := f.Add(tc.info)
		fmt.Fprint(b, tc.text)
		r := viewOf(f, Normal, 20).row(place{b.id, lineTitle}, 0)
		if got := rowText(r); got != tc.want {
			t.Errorf("%+v is drawn %q, want %q", tc.info, got, tc.want)
		}
		if ansi.StringWidth(tc.want) != cells.Width(r.cells) {
			t.Errorf("%q is %d cells wide, counted as %d", tc.want, ansi.StringWidth(tc.want), cells.Width(r.cells))
		}
		var roles []uint8
		for i, c := range r.cells {
			if mark := i < 2*len(tc.roles); mark != c.Rep {
				t.Errorf("%q: cell %d: a mark is %v, of the text is %v", tc.want, i, mark, !c.Rep)
			} else if mark && i%2 == 0 {
				roles = append(roles, c.Role)
			} else if !mark && c.Role != normal {
				t.Errorf("%q: the title has role %d", tc.want, c.Role)
			}
		}
		if !slices.Equal(roles, tc.roles) {
			t.Errorf("%q: marks have roles %v, want %v", tc.want, roles, tc.roles)
		}
	}
}

func TestTitleFit(t *testing.T) {
	const long = "abcdefghijklmnopqrstuvwxyz"
	for _, tc := range []struct {
		title, about, note string
		w                  int
		want               string
	}{
		{long, "", "61%", 24, "▸ … abcdefghijklmn…  61%"},
		{long, "", "no way out of the room", 24, "▸ … abcdefghi…  no way …"},
		{long, "", "", 24, "▸ … abcdefghijklmnopqrs…"},
		{"abc", "", "61%", 24, "▸ … abc              61%"},
		{long[:20], "", "", 24, "▸ … abcdefghijklmnopqrst"}, // it just fits
		{long[:15], "", "61%", 24, "▸ … abcdefghijklmno  61%"},
		{long, "", "61%", 5, "▸ … …"},
		{long, "", "61%", 9, "▸ … abcd…"},
		{long, "", "61%", 10, "▸ … abcde…"}, // room for a cell of the note, but not to say that it was cut
		{long, "", "6", 10, "▸ … ab…  6"},
		{long, "", "61%", 12, "▸ … abc…  6…"},
		{long, "", "日本", 12, "▸ … abcdefg…"}, // nor for half of a character
		{long, "", "日本語", 14, "▸ … abcd…  日…"},
		{long, "", "日本語", 16, "▸ … abcde…   日…"},
		{long, "", "61%", 3, "▸ …"},
		{long, "", "61%", 1, "▸"},
		{"日本語", "", "", 9, "▸ … 日本…"},
		{"日本語", "", "", 8, "▸ … 日…"}, // half of a character is not drawn

		{"move", "the big lamp", "61%", 40, "▸ … move · the big lamp              61%"},
		{"move", "the big lamp", "61%", 28, "▸ … move · the big lamp  61%"},
		{"move", "the big lamp", "61%", 27, "▸ … move · the big la…  61%"},
		{"move", "the big lamp", "", 22, "▸ … move · the big la…"},
		{"move", "the big lamp", "61%", 18, "▸ … move · t…  61%"},
		{"move", "the big lamp", "61%", 17, "▸ … move · …  61%"},
		{"move", "the big lamp", "61%", 15, "▸ … move …  61%"},
		{"move", "the big lamp", "61%", 14, "▸ … move…  61%"}, // the title is whole, but not all there is
		{"move", "the big lamp", "61%", 13, "▸ … move…  6…"},  // half the room is the title's
		{"move", "the big lamp", "", 8, "▸ … mov…"},
		{"move", "日本語", "", 14, "▸ … move · 日…"},
		{"move", "日本語", "", 13, "▸ … move · …"},
		{"move", "日本語", "", 17, "▸ … move · 日本語"},
	} {
		f := quietFeed(0)
		b := f.Add(Info{Title: tc.title, About: tc.about, Note: tc.note, State: Running})
		fmt.Fprint(b, "x")
		v := viewOf(f, Normal, tc.w)
		p := place{b.id, lineTitle}
		r := v.row(p, 0)
		if got := strings.TrimRight(rowText(r), " "); got != tc.want {
			t.Errorf("%d cells: %q, want %q", tc.w, got, tc.want)
		}
		// Each cell stands for its part of the text a copy holds, and the last
		// of what was cut for all that is missing.
		text, whole := v.text(p), tc.title
		if tc.about != "" {
			whole += " · " + tc.about
		}
		if want := strings.TrimSuffix(whole+"  "+tc.note, "  "); text != want {
			t.Errorf("text %q, want %q", text, want)
		}
		for _, c := range r.cells {
			if c.Rep {
				continue
			}
			cut, end := c.G == "…", len(whole)
			if c.Off >= end {
				end = len(text)
			}
			if got := text[c.Off : c.Off+c.N]; got != c.G && (!cut || c.Off+c.N != end) {
				t.Errorf("%d cells: %q stands for %q", tc.w, c.G, got)
			}
			if muted := cut || c.Off >= len(whole); (c.Role == uint8(ntconsole.RoleMuted)) != muted {
				t.Errorf("%d cells: %q has role %d", tc.w, c.G, c.Role)
			}
		}
	}
}

// A row that is cut says so, and one that is not does not: whatever is in it, it
// is the start of the text, as wide as fits.
func TestCutRowSaysSo(t *testing.T) {
	texts := append([]string{"a\u0600b", "\u0600", "x…", "क्षक्ष"}, hostile...)
	for _, title := range texts {
		for _, about := range texts {
			for _, note := range append([]string{"61%", "日本語"}, texts...) {
				f := quietFeed(0)
				b := f.Add(Info{Title: "x" + title, About: about, Note: note})
				i := b.Info()
				whole := i.Title
				if i.About != "" {
					whole += " · " + i.About
				}
				for w := range 60 {
					v := viewOf(f, Normal, w)
					row := v.row(place{b.id, lineTitle}, 0)
					if got := ansi.StringWidth(rowText(row)); got > w {
						t.Fatalf("%+q in %d cells is %d wide", rowText(row), w, got)
					}
					var shown, noted []cells.Cell
					cut := false
					for _, c := range row.cells {
						switch {
						case c.Rep:
						case c.Off >= len(whole)+noteGap:
							noted = append(noted, c)
						case c.Role == uint8(ntconsole.RoleMuted):
							cut = true
							if c.G != "…" || c.Off+c.N != len(whole) {
								t.Fatalf("%+q in %d cells: the end is %+v", whole, w, c)
							}
						case cut:
							t.Fatalf("%+q in %d cells: %q comes after the cut", whole, w, c.G)
						default:
							shown = append(shown, c)
						}
					}
					all := cells.Append(nil, i.Title, 0, 0)
					if i.About != "" {
						all = append(cells.Append(all, " · ", 0, 0), cells.Append(nil, i.About, 0, 0)...)
					}
					for n, c := range shown {
						if c.G != all[n].G {
							t.Fatalf("%+q in %d cells: cell %d is %q, want %q", whole, w, n, c.G, all[n].G)
						}
					}
					if missing := cells.Width(all) > cells.Width(shown); missing != cut && w > 2 {
						t.Fatalf("%+q in %d cells is drawn %+q: missing something %v, and says so %v", whole, w, rowText(row), missing, cut)
					}
					if len(noted) > 0 {
						wantStart(t, i.Note, len(whole)+noteGap, noted)
					}
				}
			}
		}
	}
}

// wantStart checks that shown, the cells of a row, are all of note, which is at
// byte off of the text, or else its start and a "…" that stands for the rest.
func wantStart(t *testing.T, note string, off int, shown []cells.Cell) {
	t.Helper()
	all := cells.Append(nil, note, off, uint8(ntconsole.RoleMuted))
	if slices.Equal(shown, all) {
		return
	}
	n := len(shown) - 1
	end := shown[n]
	if end.G != "…" || end.Role != uint8(ntconsole.RoleMuted) || end.Off+end.N != off+len(note) || n >= len(all) || end.Off != all[n].Off {
		t.Fatalf("the note %+q ends with %+v", note, end)
	}
	if !slices.Equal(shown[:n], all[:n]) || cells.Width(shown[:n]) == 0 {
		t.Fatalf("the note %+q is drawn %+v", note, shown)
	}
}

// What a block is about is on its own row only. Where neighbors share one, equal
// titles are counted.
func TestAboutInSharedRow(t *testing.T) {
	f := quietFeed(0)
	for _, about := range []string{"the hall", "the yard", "the roof"} {
		fmt.Fprint(f.Add(Info{Title: "inspect", About: about, Note: "trusted", State: Done}), "ok")
	}
	v := viewOf(f, Summary, 40)
	wantDraw(t, v, "▸ ✓ inspect ×3")
	p, _ := v.first()
	if got := v.text(p); got != "inspect ×3" {
		t.Errorf("a copy of the shared row is %q", got)
	}
	f.Blocks()[0].run.open = true
	wantDraw(t, v, `▾ ✓ inspect ×3
▸ ✓ inspect · the hall           trusted
▸ ✓ inspect · the yard           trusted
▸ ✓ inspect · the roof           trusted`)
	f.Blocks()[1].Update(func(i *Info) { i.About = "" })
	f.Blocks()[2].Update(func(i *Info) { i.Title, i.About = "", "the cellar" }) // it keeps its title
	wantDraw(t, v, `▾ ✓ inspect ×3
▸ ✓ inspect · the hall           trusted
▸ ✓ inspect                      trusted
▸ ✓ inspect · the cellar         trusted`)
	// One alone has its own row at every level.
	f = quietFeed(0)
	f.Add(Info{Title: "inspect", About: "the hall"})
	wantDraw(t, viewOf(f, Summary, 40), "  inspect · the hall")
}

func TestHandBeatsLevel(t *testing.T) {
	for _, tc := range []struct {
		d    Detail
		hand int8
		info bool
		want bool
	}{
		{Normal, 0, false, false}, {Normal, 0, true, true}, {Normal, 1, false, true}, {Normal, -1, true, false},
		{Summary, 0, true, false}, {Summary, 1, false, true}, {Summary, -1, true, false},
		{Verbose, 0, false, true}, {Verbose, 1, false, true}, {Verbose, -1, true, false},
	} {
		f := quietFeed(0)
		b := f.Add(Info{Title: "x", Open: tc.info})
		b.hand = tc.hand
		if got := viewOf(f, tc.d, 20).open(b); got != tc.want {
			t.Errorf("at %v, by hand %d, Open %v: open %v", tc.d, tc.hand, tc.info, got)
		}
		if p := f.Add(Info{}); !viewOf(f, tc.d, 20).open(p) {
			t.Errorf("at %v a plain block is closed", tc.d)
		}
	}
}

func TestSharedRow(t *testing.T) {
	f := quietFeed(0)
	a := f.Add(Info{Title: "a", Open: true})
	fmt.Fprint(a, "text")
	v := viewOf(f, Summary, 20)
	wantDraw(t, v, "▸ a")
	b := f.Add(Info{Title: "b"})
	wantDraw(t, v, "▸ a, b")
	// Under an open shared row the blocks are as at Normal.
	a.run.open = true
	wantDraw(t, v, "▾ a, b\n▾ a\n  text\n  b")
	// A plain block between them keeps two from sharing a row.
	f.logged(entry(t, ntconsole.KindOutput, "out"))
	f.Add(Info{Title: "c"})
	wantDraw(t, v, "▾ a, b\n▾ a\n  text\n  b\nout\n  c")
	_ = b
}

// Ten thousand titles make a row as quickly as ten.
func TestSharedRowIsCut(t *testing.T) {
	allocs := func(n int) float64 {
		f := quietFeed(0)
		for i := range n {
			f.Add(Info{Title: fmt.Sprintf("step %05d", i), State: Failed})
		}
		v := viewOf(f, Summary, 40)
		p, _ := v.first()
		if got := rowText(v.row(p, 0)); !strings.Contains(got, "…  "+strconv.Itoa(n)+" failed") {
			t.Errorf("%d blocks are drawn %q, which does not say that there are more", n, got)
		}
		if got, want := rowText(v.row(p, 0)), "step 00000, step 00001"; !strings.Contains(got, want) {
			t.Errorf("%d blocks are drawn %q", n, got)
		}
		c := v.row(p, 0).cells
		last := c[len(c)-1]
		if text := v.text(p); text[last.Off:last.Off+last.N] != "d" || last.Off+last.N != len(text) {
			t.Errorf("the note's end is not the text's")
		}
		return testing.AllocsPerRun(20, func() { v.row(p, 0) })
	}
	if a, b := allocs(100), allocs(5000); b > a+2 {
		t.Errorf("%v allocations for 100 blocks, %v for 5,000", a, b)
	}
}

func TestRemoteMarkOnEveryRow(t *testing.T) {
	f := quietFeed(0)
	f.logged(entry(t, ntconsole.KindRemote, "one two three"))
	wantDraw(t, viewOf(f, Normal, 8), "⇢ one\n⇢ two\n⇢ three")
}

func TestLostRow(t *testing.T) {
	f := quietFeed(4)
	b := f.Add(Info{Title: "big", Open: true})
	fmt.Fprint(b, "a\nb\nc\nd\n")
	v := viewOf(f, Normal, 40)
	wantDraw(t, v, "▾ big\n  1 earlier line is gone\n  b\n  c\n  d")
	b.lost = 1204
	wantDraw(t, v, "▾ big\n  1,204 earlier lines are gone\n  b\n  c\n  d")
	r := v.row(place{b.id, lineLost}, 0)
	for _, c := range r.cells {
		if !c.Rep || c.G != " " && c.Role != uint8(ntconsole.RoleMuted) {
			t.Fatalf("a cell of it is %+v", c)
		}
	}
	if got := v.text(place{b.id, lineLost}); got != "" {
		t.Errorf("a copy of it holds %q", got)
	}
}

func TestResolve(t *testing.T) {
	f, bs := sample(t)
	fetch, maps, pack := bs[0].id, bs[1].id, bs[2].id
	echo := f.blocks[0].id
	for _, tc := range []struct {
		what    string
		d       Detail
		p, want place
	}{
		{"a line in view", Normal, place{maps, 0}, place{maps, 0}},
		{"a line of a closed block", Normal, place{fetch, 0}, place{fetch, lineTitle}},
		{"a line in a closed run", Summary, place{maps, 0}, place{fetch, lineShared}},
		{"a title in a closed run", Summary, place{pack, lineTitle}, place{fetch, lineShared}},
		{"a shared row that is no more", Normal, place{fetch, lineShared}, place{fetch, lineTitle}},
		{"a block that is gone", Normal, place{-5, 0}, place{echo, 0}},
		{"an unfinished line that ended", Normal, place{pendingBlock, 0}, place{pack, lineTitle}},
		{"a line past the last", Normal, place{maps, 99}, place{maps, 0}},
	} {
		if got, ok := viewOf(f, tc.d, 32).resolve(tc.p); !ok || got != tc.want {
			t.Errorf("%s: %v becomes %v, %v; want %v", tc.what, tc.p, got, ok, tc.want)
		}
	}
	// Text that was replaced: the line that stands where it did, for an anchor.
	m := bs[1]
	three := []ntconsole.Line{{{Text: "x"}}, {{Text: "y"}}, {{Text: "z"}}}
	m.Replace(three...)
	v := viewOf(f, Normal, 32)
	a := v.anchor(rowAt{p: place{maps, m.base + 1}})
	for _, lines := range [][]ntconsole.Line{three, three, nil, three, three[:1]} {
		m.Replace(lines...)
	}
	m.Replace(three...)
	if got, _ := v.resolve(a.p); got != (place{maps, m.base}) {
		t.Errorf("the second of three lines, replaced, becomes %v, want line %d", got, m.base)
	}
	if f.sees(nil, &a); a.p != (place{maps, m.base + 1}) {
		t.Errorf("an anchor at the second of three lines, replaced, is at %v, want line %d", a.p, m.base+1)
	}
	if _, ok := viewOf(quietFeed(0), Normal, 32).resolve(place{3, 3}); ok {
		t.Error("something to show in an empty feed")
	}
	// A plain block with nothing in it has no place: the next one stands in.
	f2 := quietFeed(0)
	empty, after := f2.Add(Info{}), f2.Add(Info{Title: "after"})
	if got, ok := viewOf(f2, Normal, 32).resolve(place{empty.id, 0}); !ok || got != (place{after.id, lineTitle}) {
		t.Errorf("an empty plain block becomes %v, %v", got, ok)
	}
}

func TestWalkIsReversible(t *testing.T) {
	f, bs := sample(t)
	f.logged(entry(t, ntconsole.KindOutput, "one"))
	f.Add(Info{}) // nothing to show
	f.logged(entry(t, ntconsole.KindOutput, "two"))
	f.Add(Info{Title: "alone"})
	bs[1].lost = 3
	var pending []ntconsole.Entry
	pending = append(pending, entry(t, ntconsole.KindOutput, "50%"), entry(t, ntconsole.KindError, "bad"))
	for _, d := range []Detail{Normal, Summary, Verbose} {
		for _, open := range []bool{false, true} {
			bs[0].run.open = open
			v := viewOf(f, d, 32)
			v.pending = pending
			ps := walk(t, v)
			var back []place
			for p, ok := v.last(); ok; p, ok = v.prev(p) {
				back = append(back, p)
			}
			slices.Reverse(back)
			if !slices.Equal(ps, back) {
				t.Errorf("%v, open %v: forward %v, back %v", d, open, ps, back)
			}
			for _, p := range ps {
				if got, ok := v.resolve(p); !ok || got != p {
					t.Errorf("%v is shown, but becomes %v", p, got)
				}
			}
		}
	}
}

func TestPendingRows(t *testing.T) {
	f, _ := sample(t)
	v := viewOf(f, Normal, 32)
	v.pending = []ntconsole.Entry{entry(t, ntconsole.KindError, "50%")}
	wantDraw(t, v, sampleNormal+"\n50%")
	p, _ := v.last()
	if r := v.row(p, 0); r.cells[0].Role != uint8(ntconsole.RoleError) || v.text(p) != "50%" {
		t.Errorf("drawn %+v, text %q", r.cells[0], v.text(p))
	}
}

func TestHostileTitles(t *testing.T) {
	for _, title := range hostile {
		for _, note := range hostile {
			f := quietFeed(0)
			b := f.Add(Info{Title: "x" + title, Note: note, State: Failed})
			for _, d := range []Detail{Normal, Summary} {
				if d == Summary {
					f.Add(Info{Title: title + "y"})
				}
				for w := range 41 {
					v := viewOf(f, d, w)
					p, _ := v.first()
					if n := v.count(p); n != 1 {
						t.Fatalf("title %q takes %d rows", title, n)
					}
					text := rowText(v.row(p, 0))
					if got := ansi.StringWidth(text); got > w {
						t.Fatalf("title %q, note %q in %d cells: %d wide: %q", title, note, w, got, text)
					}
					if strings.IndexFunc(text, unicode.IsControl) >= 0 {
						t.Fatalf("title %q, note %q: a control character in %q", title, note, text)
					}
				}
			}
			_ = b
		}
	}
}

// The rows made from the cache are those of the shared wrapping code, one for
// one, and hold the same cells.
func TestRowsAreWrapped(t *testing.T) {
	texts := append(slices.Clone(hostile), "one two  three", "      deep", "a 漢 b 漢字漢字", "word   ", strings.Repeat("long", 20))
	for _, s := range texts {
		for _, titled := range []bool{false, true} {
			f := quietFeed(0)
			i := Info{Open: true}
			if titled {
				i.Title = "t"
			}
			b := f.Add(i)
			b.Append(ntconsole.Line{{Text: s, Role: ntconsole.RoleError}, {Text: s}})
			for w := 1; w < 24; w++ {
				indent := 0
				if titled && w > 2 {
					indent = 2
				}
				v := viewOf(f, Normal, w)
				for n := range b.text {
					p := place{b.id, b.base + n}
					var line []cells.Cell
					off := 0
					for _, sp := range b.text[n].line {
						line = cells.Append(line, sp.Text, off, uint8(sp.Role))
						off += len(sp.Text)
					}
					want := cells.Wrap(line, w-indent)
					if got := v.count(p); got != len(want) {
						t.Fatalf("%q in %d cells: %d rows, want %d", s, w, got, len(want))
					}
					for i := range want {
						r := v.row(p, i)
						if got := r.cells[indent:]; !slices.Equal(got, want[i]) {
							t.Fatalf("%q in %d cells, row %d: %+v, want %+v", s, w, i, got, want[i])
						}
						if r.last != (i == len(want)-1) || r.at != p {
							t.Fatalf("%q in %d cells, row %d is %+v", s, w, i, r)
						}
					}
				}
			}
		}
	}
}

func TestDetailString(t *testing.T) {
	for i, want := range []string{"normal", "summary", "verbose"} {
		if got := Detail(i).String(); got != want {
			t.Errorf("Detail(%d) = %q, want %q", i, got, want)
		}
	}
}

// The cache keeps what the last frame used, and nothing of a line that
// changed.
func TestCache(t *testing.T) {
	f := quietFeed(0)
	b := f.Add(Info{Title: "x", Open: true})
	fmt.Fprint(b, "one two")
	v := viewOf(f, Normal, 7)
	wantDraw(t, v, "▾ x\n  one\n  two")
	fmt.Fprint(b, " six")
	wantDraw(t, v, "▾ x\n  one\n  two\n  six")
	v.w = 20
	wantDraw(t, v, "▾ x\n  one two six")
	v.cache.sweep()
	if n := len(v.cache.lines); n != 1 {
		t.Errorf("%d lines kept after a frame that drew one", n)
	}
	v.cache.sweep()
	if n := len(v.cache.lines); n != 0 {
		t.Errorf("%d lines kept after a frame that drew none", n)
	}
}

// A character too wide for what a mark leaves is dropped, as the core drops
// it, and the row still fits.
func TestWideCharacterBesideMark(t *testing.T) {
	likeCore(t, 3, "本a", "⇢ a")
}

// Text can begin with a character that joins the mark's last one, and makes it
// wider. The two are then the mark, here one too wide to stand on each row.
func TestCharacterJoinsMark(t *testing.T) {
	likeCore(t, 3, "\ufe0f  d", "⇢ \ufe0f", " d")
	likeCore(t, 4, "\ufe0fab", "⇢ \ufe0fa", "⇢ \ufe0fb")
}

// likeCore checks the rows of a line from elsewhere, and that they are drawn as
// the core draws them.
func likeCore(t *testing.T, w int, text string, want ...string) {
	t.Helper()
	c := newCon(t, w, 6)
	c.Log.AddMarked(ntconsole.KindRemote, "⇢ ", text)
	var got []string
	for _, l := range c.Screen().Log {
		got = append(got, l.Text())
	}
	if !slices.Equal(got, want) {
		t.Errorf("%q in %d cells is %q, want %q", text, w, got, want)
	}
	core := ntconsole.Layout(c.Model.Screen(), w, 6)
	for y, got := range rows(c) {
		if w := strings.TrimRight(core[y].Text(), " "); got != w {
			t.Errorf("row %d is %q, the core draws %q", y, got, w)
		}
	}
}
