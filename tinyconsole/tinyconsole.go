// Copyright (c) 2026 Neomantra Corp.

// Package tinyconsole draws an ntconsole Screen with TinyBubbles: [Fill]
// lays the screen out in a character grid, [Theme] colors the roles, and
// [Draw] paints the result onto an [image.RGBA], translucent over whatever
// is already there. It is the only ntconsole package that imports
// TinyBubbles.
//
// TinyBubbles draws one rune per cell, so a grapheme wider than one cell
// (CJK, emoji) or made of several runes (combining marks, ZWJ sequences)
// shows only its first rune, followed by blank padding cells to keep the
// columns of the rest of the row aligned. That is a TinyBubbles limit.
package tinyconsole

import (
	"image"
	"image/color"
	"sync"

	"github.com/charmbracelet/x/ansi"
	"nimbleterminal.dev/ntconsole"
	"nimbleterminal.dev/tinybubbles"
)

// background is the theme's panel color: the one color [RGBA] blends.
var background = color.RGBA{R: 10, G: 14, B: 22, A: 255}

// Fill draws s into b, which is cleared first, for font f. The layout is
// that of [ntconsole.Layout] (and so of ntconsole.RenderTerm): the prompt on
// the bottom row with its cursor, the completion list above it, the log
// wrapped bottom-up above that, and the "more below" marker while scrolled
// back. A cell's StyleID is its span's Role; the cursor cell is
// StyleID(RoleCursor), and the mouse selection is StyleID(RoleSelected). When f is a [GlyphSet], a rune it lacks becomes an
// ASCII stand-in it has (· → ., — – − → -, × → x, → → >, ° → o), else '?'.
func Fill(b *tinybubbles.Buffer, s ntconsole.Screen, f tinybubbles.Font) {
	FillFramed(b, s, f, nil)
}

// FillFramed is [Fill] inside the box of frame: the layout is that of
// [ntconsole.LayoutFramed], with the frame's glyphs (Tiny5 Mono has the box
// drawing ones) on the buffer's outer cells in StyleID(RoleMuted) and the
// content inside them. A nil frame, or a buffer too small to frame, is Fill.
func FillFramed(b *tinybubbles.Buffer, s ntconsole.Screen, f tinybubbles.Font, frame *ntconsole.Frame) {
	w, h := b.Size()
	b.Clear(tinybubbles.Normal)
	for y, row := range ntconsole.LayoutFramed(s, w, h, frame) {
		x := 0
		for _, sp := range row {
			style := styleOf(sp.Role)
			text := sp.Text
			for text != "" {
				g, gw := ansi.FirstGraphemeCluster(text, ansi.GraphemeWidth)
				if g == "" { // defensive: never loop forever
					g, gw = text[:1], 0
				}
				text = text[len(g):]
				for i := 0; i < gw; i++ {
					c := tinybubbles.Cell{Style: style}
					if i == 0 {
						c.Rune = glyphFor(f, firstRune(g))
					}
					b.Set(x, y, c)
					x++
				}
			}
		}
	}
}

// styleOf is the TinyBubbles style a role is drawn with: its own, but for
// the mouse selection, which TinyBubbles' eight styles have no room for and
// which is drawn as Selected.
func styleOf(r ntconsole.Role) tinybubbles.StyleID {
	if r == ntconsole.RoleSelection {
		return tinybubbles.StyleID(ntconsole.RoleSelected)
	}
	return tinybubbles.StyleID(r)
}

func firstRune(g string) rune {
	for _, r := range g {
		return r
	}
	return 0
}

// Theme returns the eight styles for the roles: the colors of
// ntconsole.DefaultTermTheme (accent cyan, error red, muted grey, prompt
// green) on a dark panel, the cursor inverse. Every style but Selected and
// Cursor has the panel color, RGB (10, 14, 22), as its background; that is
// the color [RGBA] blends with the image beneath, while selection and cursor
// cells are opaque.
func Theme() tinybubbles.Theme {
	fg := func(r, g, b uint8) tinybubbles.Style {
		return tinybubbles.Style{Foreground: color.RGBA{R: r, G: g, B: b, A: 255}, Background: background}
	}
	var t tinybubbles.Theme
	t.Styles[ntconsole.RoleNormal] = fg(226, 230, 238)
	t.Styles[ntconsole.RoleAccent] = fg(95, 175, 255)
	t.Styles[ntconsole.RoleSelected] = tinybubbles.Style{
		Foreground: color.RGBA{R: 255, G: 255, B: 255, A: 255},
		Background: color.RGBA{R: 34, G: 64, B: 104, A: 255},
	}
	t.Styles[ntconsole.RoleMuted] = fg(122, 130, 146)
	t.Styles[ntconsole.RoleError] = fg(255, 95, 95)
	t.Styles[ntconsole.RoleEcho] = fg(150, 150, 150)
	t.Styles[ntconsole.RolePrompt] = fg(135, 215, 135)
	t.Styles[ntconsole.RoleCursor] = tinybubbles.Style{
		Foreground: background,
		Background: color.RGBA{R: 226, G: 230, B: 238, A: 255},
	}
	return t
}

// renderer is a TinyBubbles Renderer with the display and grid it draws.
type renderer struct {
	disp *RGBA
	r    *tinybubbles.Renderer
	buf  *tinybubbles.Buffer
}

type rendererKey struct{ w, h, scale int }

// maxRenderers bounds the renderer cache; a window being resized visits many
// sizes.
const maxRenderers = 4

var (
	mu        sync.Mutex
	renderers = map[rendererKey]*renderer{}
)

// Draw paints s over rect of img as a translucent console panel: the grid
// has as many columns and rows of [Tiny5Mono]'s 6×9 cell, each pixel scale
// times larger, as fit in rect, and the rest of rect is shaded to match.
// alpha is the opacity of the panel color over the image (0 transparent, 255
// opaque); glyphs, cursor and selection are always opaque. A rect too small
// for one cell draws nothing.
//
// Draw keeps one TinyBubbles Renderer per rect size. A Renderer redraws only
// the cells that changed since its last frame, which is wrong over an image
// that changes underneath, so every Draw invalidates it. Draw is safe for
// concurrent use; calls are serialized.
func Draw(img *image.RGBA, rect image.Rectangle, s ntconsole.Screen, scale int, alpha uint8) error {
	return DrawFramed(img, rect, s, scale, alpha, nil)
}

// DrawFramed is [Draw] with frame drawn on the panel's outer cells and the
// console inside them, so the text sits a cell away from the edge of rect (see
// [FillFramed]). A nil frame, or a panel too small to frame, is Draw.
func DrawFramed(img *image.RGBA, rect image.Rectangle, s ntconsole.Screen, scale int, alpha uint8, frame *ntconsole.Frame) error {
	scale = max(1, scale)
	rect = rect.Intersect(img.Rect)
	font := Tiny5Mono()
	fw, fh := font.Size()
	cw, ch := int(fw)*scale, int(fh)*scale
	cols, rows := rect.Dx()/cw, rect.Dy()/ch
	if cols < 1 || rows < 1 {
		return nil
	}
	panel := image.Rect(rect.Min.X, rect.Min.Y, rect.Min.X+cols*cw, rect.Min.Y+rows*ch)

	mu.Lock()
	defer mu.Unlock()
	key := rendererKey{panel.Dx(), panel.Dy(), scale}
	rd := renderers[key]
	if rd == nil {
		disp := &RGBA{Scale: scale}
		disp.Img = img.SubImage(panel).(*image.RGBA)
		r, err := tinybubbles.NewRenderer(disp, font, Theme())
		if err != nil {
			return err
		}
		if len(renderers) >= maxRenderers {
			clear(renderers)
		}
		rd = &renderer{disp: disp, r: r, buf: tinybubbles.NewBuffer(cols, rows)}
		renderers[key] = rd
	}
	rd.disp.Img = img.SubImage(panel).(*image.RGBA)
	rd.disp.Alpha = alpha
	FillFramed(rd.buf, s, font, frame)
	rd.r.Invalidate()
	if err := rd.r.Render(rd.buf); err != nil {
		return err
	}
	shade(img, rect, panel, alpha)
	return nil
}

// shade blends the panel color over the part of rect outside panel (the
// pixels left over when rect is not a whole number of cells).
func shade(img *image.RGBA, rect, panel image.Rectangle, alpha uint8) {
	for y := rect.Min.Y; y < rect.Max.Y; y++ {
		for x := rect.Min.X; x < rect.Max.X; x++ {
			if (image.Point{X: x, Y: y}).In(panel) {
				continue
			}
			i := img.PixOffset(x, y)
			blendPix(img.Pix[i:i+4:i+4], background, alpha)
		}
	}
}
