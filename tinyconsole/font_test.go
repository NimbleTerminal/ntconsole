// Copyright (c) 2026 Neomantra Corp.

package tinyconsole

import (
	"image"
	"image/color"
	"testing"

	"nimbleterminal.dev/ntconsole"
	"nimbleterminal.dev/tinybubbles"
	"tinygo.org/x/drivers"
)

// pixels records the pixels a font sets.
type pixels map[image.Point]bool

func (p pixels) Size() (int16, int16)              { return 100, 100 }
func (p pixels) Display() error                    { return nil }
func (p pixels) SetPixel(x, y int16, _ color.RGBA) { p[image.Pt(int(x), int(y))] = true }

var _ drivers.Displayer = pixels(nil)

func glyphPixels(r rune) pixels {
	p := pixels{}
	Tiny5Mono().DrawGlyph(p, 10, 20, r, color.RGBA{A: 255})
	return p
}

func TestTiny5MonoGlyphs(t *testing.T) {
	f := Tiny5Mono()
	if w, h := f.Size(); w != 6 || h != 9 {
		t.Fatalf("Size = %d×%d, want 6×9", w, h)
	}
	gs := f.(GlyphSet)
	for _, r := range "gi—×·°−→─█?▸▾✓✗…↑↓←⇢" {
		if !gs.HasGlyph(r) {
			t.Errorf("no glyph for %q", r)
		}
		p := glyphPixels(r)
		if len(p) == 0 {
			t.Errorf("%q draws nothing", r)
		}
		for pt := range p {
			if pt.X < 10 || pt.X >= 16 || pt.Y < 20 || pt.Y >= 29 {
				t.Errorf("%q sets %v, outside its cell", r, pt)
			}
		}
	}
	for _, r := range []rune{'漢', '‪', 0x1F600, 0} {
		if gs.HasGlyph(r) {
			t.Errorf("unexpected glyph for %U", r)
		}
	}
	if !gs.HasGlyph(' ') || len(glyphPixels(' ')) != 0 {
		t.Error("space should be a blank glyph")
	}
	// A missing rune draws as '?'.
	if got, want := glyphPixels('漢'), glyphPixels('?'); len(got) != len(want) {
		t.Errorf("missing rune draws %d pixels, '?' draws %d", len(got), len(want))
	}
	// The baseline is seven rows down: x-height letters end on row 6 and
	// g's descender reaches row 7; capitals start on row 2.
	bottom := func(r rune) (top, bot int) {
		top, bot = 99, -1
		for pt := range glyphPixels(r) {
			top, bot = min(top, pt.Y-20), max(bot, pt.Y-20)
		}
		return top, bot
	}
	for _, c := range []struct {
		r        rune
		top, bot int
	}{{'x', 3, 6}, {'g', 3, 7}, {'H', 2, 6}, {'│', 0, 8}} {
		if top, bot := bottom(c.r); top != c.top || bot != c.bot {
			t.Errorf("%q rows %d..%d, want %d..%d", c.r, top, bot, c.top, c.bot)
		}
	}
}

// lacking is a GlyphSet font that has every rune but the listed ones.
type lacking struct {
	tinybubbles.Font
	missing string
}

func (l lacking) HasGlyph(r rune) bool {
	for _, m := range l.missing {
		if m == r {
			return false
		}
	}
	return true
}

func TestFillFallback(t *testing.T) {
	s := ntconsole.Screen{
		Prompt: ntconsole.Line{{Text: "·—–−×→°é漢", Role: ntconsole.RoleNormal}},
		Cursor: 0,
	}
	b := tinybubbles.NewBuffer(16, 1)
	f := lacking{Font: Tiny5Mono(), missing: "·—–−×→°é漢>"}
	Fill(b, s, f)
	// → has no stand-in once '>' is missing too; é and 漢 have none.
	if got, want := string([]rune(rowText(b, 0))[:10]), ".---x?o??"+" "; got != want {
		t.Errorf("fallbacks = %q, want %q", got, want)
	}
	// Tiny5 Mono has them all but 漢.
	Fill(b, s, Tiny5Mono())
	if got, want := string([]rune(rowText(b, 0))[:10]), "·—–−×→°é? "; got != want {
		t.Errorf("Tiny5 Mono = %q, want %q", got, want)
	}
}

// ascii is a GlyphSet font that has only ASCII.
type ascii struct{ tinybubbles.Font }

func (ascii) HasGlyph(r rune) bool { return r < 0x7F }

func TestFillFallbackMarks(t *testing.T) {
	const marks = "▸▾✓✗…↑↓←⇢│"
	s := ntconsole.Screen{Prompt: ntconsole.Line{{Text: marks}}}
	b := tinybubbles.NewBuffer(11, 1)
	Fill(b, s, ascii{Tiny5Mono()})
	if got, want := rowText(b, 0)[:10], "+-vx~^v<>|"; got != want {
		t.Errorf("stand-ins for %s = %q, want %q", marks, got, want)
	}
}

func TestDrawTiny5MonoGrid(t *testing.T) {
	// Two full blocks with a space between, cursor after: at scale 2 each
	// cell is 12×18 pixels, and the prompt is the panel's bottom row.
	const scale = 2
	s := ntconsole.Screen{
		Following: true,
		Prompt:    ntconsole.Line{{Text: "█ █", Role: ntconsole.RoleNormal}},
		Cursor:    len("█ █"),
	}
	img := gradient(200, 100)
	if err := Draw(img, img.Rect, s, scale, 255); err != nil {
		t.Fatal(err)
	}
	cw, ch := 6*scale, 9*scale
	rows := 100 / ch
	fg := Theme().Styles[ntconsole.RoleNormal].Foreground
	y0 := (rows - 1) * ch
	for y := y0 - 1; y < y0+ch; y++ {
		for x := 0; x < 4*cw; x++ {
			want := background
			if y >= y0 && (x < cw || x >= 2*cw) { // blocks and cursor
				want = fg
			}
			if got := img.RGBAAt(x, y); got != want {
				t.Fatalf("pixel (%d,%d) = %v, want %v", x, y, got, want)
			}
		}
	}
}
