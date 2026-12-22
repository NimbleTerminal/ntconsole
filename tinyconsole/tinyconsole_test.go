// Copyright (c) 2026 Neomantra Corp.

package tinyconsole

import (
	"bytes"
	"image"
	"image/color"
	"strings"
	"testing"

	"nimbleterminal.dev/ntconsole"
	"nimbleterminal.dev/tinybubbles"
)

func rowText(b *tinybubbles.Buffer, y int) string {
	w, _ := b.Size()
	var out []rune
	for x := 0; x < w; x++ {
		r := b.At(x, y).Rune
		if r == 0 {
			r = ' '
		}
		out = append(out, r)
	}
	return string(out)
}

func TestFillLayout(t *testing.T) {
	s := ntconsole.Screen{
		Log: []ntconsole.Line{
			{{Text: "one", Role: ntconsole.RoleNormal}},
			{{Text: "boom", Role: ntconsole.RoleError}},
			{{Text: "three", Role: ntconsole.RoleAccent}},
		},
		Following: true,
		Prompt:    ntconsole.Line{{Text: "> ", Role: ntconsole.RolePrompt}, {Text: "ab", Role: ntconsole.RoleNormal}},
		Cursor:    4,
	}
	b := tinybubbles.NewBuffer(20, 5)
	Fill(b, s, Tiny5Mono())

	if got := rowText(b, 4)[:5]; got != "> ab " {
		t.Errorf("prompt row = %q", rowText(b, 4))
	}
	if c := b.At(4, 4); c.Style != tinybubbles.StyleID(ntconsole.RoleCursor) {
		t.Errorf("cursor cell = %+v, want StyleID(RoleCursor)", c)
	}
	if c := b.At(0, 4); c.Style != tinybubbles.StyleID(ntconsole.RolePrompt) {
		t.Errorf("prompt marker style = %d", c.Style)
	}
	// The log fills from the bottom up, directly above the prompt.
	for y, want := range map[int]string{3: "three", 2: "boom", 1: "one"} {
		if got := rowText(b, y)[:len(want)]; got != want {
			t.Errorf("row %d = %q, want %q", y, rowText(b, y), want)
		}
	}
	if rowText(b, 0) != "                    " {
		t.Errorf("row 0 = %q, want blank", rowText(b, 0))
	}
	if c := b.At(0, 2); c.Style != tinybubbles.StyleID(ntconsole.RoleError) {
		t.Errorf("error line style = %d, want RoleError", c.Style)
	}
	if c := b.At(0, 3); c.Style != tinybubbles.StyleID(ntconsole.RoleAccent) {
		t.Errorf("accent line style = %d, want RoleAccent", c.Style)
	}
	// Normal is StyleID 0 and the first four roles match TinyBubbles' IDs.
	if tinybubbles.StyleID(ntconsole.RoleSelected) != tinybubbles.Selected || tinybubbles.StyleID(ntconsole.RoleMuted) != tinybubbles.Muted {
		t.Error("roles and TinyBubbles style IDs drifted apart")
	}
}

func TestFillMatchesTermRows(t *testing.T) {
	s := ntconsole.Screen{
		Log: []ntconsole.Line{
			{{Text: "a long log line that must wrap onto several rows", Role: ntconsole.RoleNormal}},
			{{Text: "tail", Role: ntconsole.RoleMuted}},
		},
		List: []ntconsole.Line{
			{{Text: "load", Role: ntconsole.RoleSelected}, {Text: "  ", Role: ntconsole.RoleMuted}, {Text: "file", Role: ntconsole.RoleMuted}},
		},
		Prompt: ntconsole.Line{{Text: "> /lo", Role: ntconsole.RoleNormal}},
		Cursor: 5,
	}
	const w, h = 16, 8
	b := tinybubbles.NewBuffer(w, h)
	Fill(b, s, Tiny5Mono())
	for y, l := range ntconsole.Layout(s, w, h) {
		var want []rune
		for _, sp := range l {
			want = append(want, []rune(sp.Text)...)
		}
		got := []rune(rowText(b, y))
		for x, r := range want {
			if got[x] != r {
				t.Errorf("row %d = %q, want prefix %q", y, string(got), string(want))
				break
			}
		}
	}
	// The scrolled-back marker takes the log's last row.
	s.Following = false
	Fill(b, s, Tiny5Mono())
	if got := rowText(b, 5)[:16]; got != "-- more below --" {
		t.Errorf("row 5 = %q, want the more-below marker", got)
	}
}

func TestFillWideGraphemes(t *testing.T) {
	// "漢x": the wide character takes two columns, so x sits in column 2.
	// Tiny5 Mono has no 漢, so it shows as '?'; a font that cannot say
	// which glyphs it has gets the rune itself.
	s := ntconsole.Screen{
		Prompt: ntconsole.Line{{Text: "漢x", Role: ntconsole.RoleNormal}},
		Cursor: len("漢x"),
	}
	b := tinybubbles.NewBuffer(10, 1)
	Fill(b, s, tinybubbles.DefaultFont())
	if c := b.At(0, 0); c.Rune != '漢' {
		t.Errorf("cell 0 = %+v, want the wide rune", c)
	}
	Fill(b, s, Tiny5Mono())
	if c := b.At(0, 0); c.Rune != '?' {
		t.Errorf("cell 0 = %+v, want '?' for a rune Tiny5 Mono lacks", c)
	}
	if c := b.At(1, 0); c.Rune != 0 {
		t.Errorf("cell 1 = %+v, want blank padding", c)
	}
	if c := b.At(2, 0); c.Rune != 'x' {
		t.Errorf("cell 2 = %+v, want x", c)
	}
	if c := b.At(3, 0); c.Style != tinybubbles.StyleID(ntconsole.RoleCursor) {
		t.Errorf("cell 3 = %+v, want the cursor after the text", c)
	}

	// A combining sequence is one cell, its first rune; the next column stays put.
	s.Prompt = ntconsole.Line{{Text: "éx", Role: ntconsole.RoleNormal}}
	s.Cursor = len("éx")
	Fill(b, s, Tiny5Mono())
	if b.At(0, 0).Rune != 'e' || b.At(1, 0).Rune != 'x' {
		t.Errorf("combining: cells = %q %q, want e x", b.At(0, 0).Rune, b.At(1, 0).Rune)
	}
}

func TestRGBADisplayerScaleBlend(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 20, 20))
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = 200, 100, 0, 255
	}
	d := &RGBA{Img: img, Scale: 2, Origin: image.Pt(4, 2), Alpha: 128}
	if w, h := d.Size(); w != 8 || h != 9 {
		t.Errorf("Size = %d×%d, want 8×9", w, h)
	}
	bg := Theme().Styles[tinybubbles.Normal].Background
	d.SetPixel(1, 1, bg)
	// Block origin: Origin + (1,1)*Scale = (6, 4); it covers 2×2 pixels.
	for _, p := range []image.Point{{6, 4}, {7, 4}, {6, 5}, {7, 5}} {
		got := img.RGBAAt(p.X, p.Y)
		want := color.RGBA{R: uint8((10*128 + 200*127 + 127) / 255), G: uint8((14*128 + 100*127 + 127) / 255), B: uint8((22*128 + 127) / 255), A: 255}
		if got != want {
			t.Errorf("blended %v = %v, want %v", p, got, want)
		}
	}
	for _, p := range []image.Point{{5, 4}, {8, 4}, {6, 3}, {6, 6}} {
		if got := img.RGBAAt(p.X, p.Y); got != (color.RGBA{200, 100, 0, 255}) {
			t.Errorf("outside the block %v changed to %v", p, got)
		}
	}
	fg := color.RGBA{R: 1, G: 2, B: 3, A: 255}
	d.SetPixel(0, 0, fg)
	for _, p := range []image.Point{{4, 2}, {5, 2}, {4, 3}, {5, 3}} {
		if got := img.RGBAAt(p.X, p.Y); got != fg {
			t.Errorf("foreground %v = %v, want opaque %v", p, got, fg)
		}
	}
	// Writes past the image are clipped, not panics.
	d.SetPixel(100, 100, fg)
	d.SetPixel(-5, -5, fg)
	if err := d.Display(); err != nil {
		t.Errorf("Display = %v", err)
	}
}

func testScreen() ntconsole.Screen {
	return ntconsole.Screen{
		Log:       []ntconsole.Line{{{Text: "hello world", Role: ntconsole.RoleNormal}}, {{Text: "oops", Role: ntconsole.RoleError}}},
		Following: true,
		Prompt:    ntconsole.Line{{Text: "> ", Role: ntconsole.RolePrompt}, {Text: "/load", Role: ntconsole.RoleNormal}},
		Cursor:    7,
	}
}

func gradient(w, h int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetRGBA(x, y, color.RGBA{R: uint8(x), G: uint8(y), B: 160, A: 255})
		}
	}
	return img
}

func TestDrawIntoImage(t *testing.T) {
	base := gradient(480, 270)
	rect := image.Rect(0, 0, 480, 108)
	img := &image.RGBA{Pix: bytes.Clone(base.Pix), Stride: base.Stride, Rect: base.Rect}
	if err := Draw(img, rect, testScreen(), 1, 200); err != nil {
		t.Fatal(err)
	}
	changed := 0
	for y := 0; y < 270; y++ {
		for x := 0; x < 480; x++ {
			same := img.RGBAAt(x, y) == base.RGBAAt(x, y)
			if image.Pt(x, y).In(rect) {
				if !same {
					changed++
				}
			} else if !same {
				t.Fatalf("pixel (%d,%d) outside rect changed", x, y)
			}
		}
	}
	if changed < rect.Dx()*rect.Dy()/2 {
		t.Errorf("only %d of %d pixels inside rect changed", changed, rect.Dx()*rect.Dy())
	}

	// Repeating the draw over the same picture gives the same bytes: the
	// renderer is invalidated each time, so it does not skip unchanged cells.
	again := &image.RGBA{Pix: bytes.Clone(base.Pix), Stride: base.Stride, Rect: base.Rect}
	if err := Draw(again, rect, testScreen(), 1, 200); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(img.Pix, again.Pix) {
		t.Error("a second Draw of the same screen over the same picture differs")
	}

	// A sub-pixel-misaligned rect (not a whole number of cells) is shaded to its edge.
	odd := image.Rect(10, 20, 10+95, 20+61)
	shaded := &image.RGBA{Pix: bytes.Clone(base.Pix), Stride: base.Stride, Rect: base.Rect}
	if err := Draw(shaded, odd, testScreen(), 1, 200); err != nil {
		t.Fatal(err)
	}
	for _, p := range []image.Point{{10 + 94, 20 + 60}, {10 + 94, 20}, {10, 20 + 60}} {
		if shaded.RGBAAt(p.X, p.Y) == base.RGBAAt(p.X, p.Y) {
			t.Errorf("leftover pixel %v was not shaded", p)
		}
	}
	if shaded.RGBAAt(10+95, 20) != base.RGBAAt(10+95, 20) || shaded.RGBAAt(10, 20+61) != base.RGBAAt(10, 20+61) {
		t.Error("pixels past the rect changed")
	}

	// A rect with no room for a cell draws nothing; so does an empty one.
	tiny := &image.RGBA{Pix: bytes.Clone(base.Pix), Stride: base.Stride, Rect: base.Rect}
	if err := Draw(tiny, image.Rect(0, 0, 4, 4), testScreen(), 1, 200); err != nil || !bytes.Equal(tiny.Pix, base.Pix) {
		t.Errorf("tiny rect: err=%v, changed=%v", err, !bytes.Equal(tiny.Pix, base.Pix))
	}
}

func TestDrawScaled(t *testing.T) {
	// At scale 2 every console pixel is a 2×2 block: glyph pixels pair up.
	img := gradient(960, 540)
	if err := Draw(img, image.Rect(0, 0, 960, 216), testScreen(), 2, 255); err != nil {
		t.Fatal(err)
	}
	// Alpha 255: the panel is opaque, so pixel (1,1) is the panel color.
	if got := img.RGBAAt(1, 1); got != background {
		t.Errorf("opaque panel pixel = %v, want %v", got, background)
	}
	for y := 0; y < 216; y += 2 {
		for x := 0; x < 960; x += 2 {
			if img.RGBAAt(x, y) != img.RGBAAt(x+1, y) || img.RGBAAt(x, y) != img.RGBAAt(x, y+1) || img.RGBAAt(x, y) != img.RGBAAt(x+1, y+1) {
				t.Fatalf("block at (%d,%d) is not uniform", x, y)
			}
		}
	}
}

func TestThemeBackgrounds(t *testing.T) {
	th := Theme()
	for i, st := range th.Styles {
		opaque := i == int(ntconsole.RoleSelected) || i == int(ntconsole.RoleCursor)
		if (st.Background == background) == opaque {
			t.Errorf("style %d background %v: blended=%v, want opaque=%v", i, st.Background, st.Background == background, opaque)
		}
		if st.Foreground.A != 255 || st.Foreground == st.Background {
			t.Errorf("style %d foreground %v", i, st.Foreground)
		}
	}
}

func TestFillFramed(t *testing.T) {
	s := testScreen()
	const w, h = 24, 8
	b := tinybubbles.NewBuffer(w, h)
	FillFramed(b, s, Tiny5Mono(), &ntconsole.Frame{Title: "console"})

	// Box glyphs on the border cells, in the muted style.
	for _, c := range []struct {
		x, y int
		want rune
	}{
		{0, 0, '╭'}, {w - 1, 0, '╮'}, {0, h - 1, '╰'}, {w - 1, h - 1, '╯'},
		{0, 3, '│'}, {w - 1, 3, '│'}, {w - 1, 6, '│'}, {20, 0, '─'}, {10, h - 1, '─'},
	} {
		got := b.At(c.x, c.y)
		if got.Rune != c.want || got.Style != tinybubbles.StyleID(ntconsole.RoleMuted) {
			t.Errorf("cell (%d,%d) = %+v, want %q muted", c.x, c.y, got, c.want)
		}
	}
	if got := rowText(b, 0); !strings.HasPrefix(got, "╭─ console ─") {
		t.Errorf("top row %q", got)
	}
	if c := b.At(3, 0); c.Style != tinybubbles.StyleID(ntconsole.RoleAccent) {
		t.Errorf("title style %d, want accent", c.Style)
	}
	// Content inside: the prompt on the row above the bottom edge, from column 1,
	// and the log above it.
	if got := rowText(b, h-2); !strings.HasPrefix(got, "│> /load") {
		t.Errorf("prompt row %q", got)
	}
	if c := b.At(8, h-2); c.Style != tinybubbles.StyleID(ntconsole.RoleCursor) {
		t.Errorf("cursor cell = %+v", c)
	}
	if got := rowText(b, h-3); !strings.HasPrefix(got, "│oops") {
		t.Errorf("log row %q", got)
	}
	// Same cells as the layout.
	for y, l := range ntconsole.LayoutFramed(s, w, h, &ntconsole.Frame{Title: "console"}) {
		want := []rune(l.Text())
		got := []rune(rowText(b, y))
		for x := range want {
			if got[x] != want[x] {
				t.Errorf("row %d = %q, want %q", y, string(got), string(want))
				break
			}
		}
	}

	// nil frame and too-small buffers are plain Fill.
	plain := tinybubbles.NewBuffer(w, h)
	Fill(plain, s, Tiny5Mono())
	nilFrame := tinybubbles.NewBuffer(w, h)
	FillFramed(nilFrame, s, Tiny5Mono(), nil)
	small := tinybubbles.NewBuffer(9, 4)
	FillFramed(small, s, Tiny5Mono(), &ntconsole.Frame{Title: "x"})
	smallPlain := tinybubbles.NewBuffer(9, 4)
	Fill(smallPlain, s, Tiny5Mono())
	for y := 0; y < h; y++ {
		if rowText(plain, y) != rowText(nilFrame, y) {
			t.Errorf("nil frame row %d differs from Fill", y)
		}
		if y < 4 && rowText(small, y) != rowText(smallPlain, y) {
			t.Errorf("small buffer row %d is framed: %q", y, rowText(small, y))
		}
	}
}

func TestDrawFramed(t *testing.T) {
	base := gradient(480, 270)
	rect := image.Rect(0, 0, 480, 108) // 80×12 cells
	framed := &image.RGBA{Pix: bytes.Clone(base.Pix), Stride: base.Stride, Rect: base.Rect}
	if err := DrawFramed(framed, rect, testScreen(), 1, 255, &ntconsole.Frame{Title: "console"}); err != nil {
		t.Fatal(err)
	}
	plain := &image.RGBA{Pix: bytes.Clone(base.Pix), Stride: base.Stride, Rect: base.Rect}
	if err := Draw(plain, rect, testScreen(), 1, 255); err != nil {
		t.Fatal(err)
	}
	nilFrame := &image.RGBA{Pix: bytes.Clone(base.Pix), Stride: base.Stride, Rect: base.Rect}
	if err := DrawFramed(nilFrame, rect, testScreen(), 1, 255, nil); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(plain.Pix, nilFrame.Pix) {
		t.Error("a nil frame differs from Draw")
	}
	if bytes.Equal(plain.Pix, framed.Pix) {
		t.Fatal("the frame drew nothing")
	}
	// Muted pixels on the panel's border cells: the left edge's vertical, the
	// top edge's rule, the bottom edge's rule; none in the plain panel.
	muted := Theme().Styles[tinybubbles.Muted].Foreground
	for _, p := range []image.Point{{2, 50}, {476, 50}, {400, 4}, {200, 103}} {
		if got := framed.RGBAAt(p.X, p.Y); got != muted {
			t.Errorf("framed pixel %v = %v, want %v", p, got, muted)
		}
		if plain.RGBAAt(p.X, p.Y) == muted {
			t.Errorf("plain pixel %v is muted", p)
		}
	}
	// The content moved a cell in: the plain prompt "> " starts at column 0,
	// the framed one at column 1, so the first cell has no prompt-green pixel.
	green := Theme().Styles[tinybubbles.StyleID(ntconsole.RolePrompt)].Foreground
	has := func(img *image.RGBA, x0, y0 int) bool {
		for y := y0; y < y0+9; y++ {
			for x := x0; x < x0+6; x++ {
				if img.RGBAAt(x, y) == green {
					return true
				}
			}
		}
		return false
	}
	if !has(plain, 0, 99) || has(framed, 0, 90) || !has(framed, 6, 90) {
		t.Errorf("prompt cells: plain col 0 %v, framed col 0 %v, framed col 1 %v", has(plain, 0, 99), has(framed, 0, 90), has(framed, 6, 90))
	}
}

func TestDrawSelectionHighlight(t *testing.T) {
	plain := testScreen()
	sel := testScreen()
	sel.Log[0] = ntconsole.Line{{Text: "hello", Role: ntconsole.RoleSelection}, {Text: " world", Role: ntconsole.RoleNormal}}
	base := gradient(480, 270)
	rect := image.Rect(0, 0, 480, 108)
	a := &image.RGBA{Pix: bytes.Clone(base.Pix), Stride: base.Stride, Rect: base.Rect}
	b := &image.RGBA{Pix: bytes.Clone(base.Pix), Stride: base.Stride, Rect: base.Rect}
	if err := Draw(a, rect, plain, 1, 200); err != nil {
		t.Fatal(err)
	}
	if err := Draw(b, rect, sel, 1, 200); err != nil {
		t.Fatal(err)
	}
	// Find the row of "hello" in the layout, and compare its first five
	// cells (6×9 pixels each) and the rest.
	fw, fh := Tiny5Mono().Size()
	row := -1
	for y, l := range ntconsole.Layout(plain, rect.Dx()/int(fw), rect.Dy()/int(fh)) {
		if l.Text() == "hello world" {
			row = y
		}
	}
	if row < 0 {
		t.Fatal("no hello row")
	}
	diff := func(x0, x1 int) int {
		n := 0
		for y := row * int(fh); y < (row+1)*int(fh); y++ {
			for x := x0; x < x1; x++ {
				if a.RGBAAt(x, y) != b.RGBAAt(x, y) {
					n++
				}
			}
		}
		return n
	}
	if n := diff(0, 5*int(fw)); n < 5*int(fw)*int(fh)/2 {
		t.Errorf("only %d pixels of the selected cells differ", n)
	}
	if n := diff(5*int(fw), 11*int(fw)); n != 0 {
		t.Errorf("%d pixels of the unselected cells differ", n)
	}
	sb := tinybubbles.NewBuffer(20, 4)
	Fill(sb, sel, Tiny5Mono())
	if c := sb.At(0, 1); c.Style != tinybubbles.StyleID(ntconsole.RoleSelected) {
		t.Errorf("selected cell style %d, want Selected", c.Style)
	}
}
