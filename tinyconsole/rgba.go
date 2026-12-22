// Copyright (c) 2026 Neomantra Corp.

package tinyconsole

import (
	"image"
	"image/color"
)

// RGBA is a TinyBubbles display (drivers.Displayer) that paints onto an
// [image.RGBA], so a console can be drawn over a rendered frame.
//
// One display pixel is a Scale×Scale block of image pixels. Display pixel
// (x, y) is the block whose top-left corner is Img.Rect.Min + Origin +
// (x*Scale, y*Scale); blocks outside Img.Rect are clipped.
//
// A pixel of the theme's background colour (see [Theme]) is blended over
// what is already in the image with opacity Alpha, so the picture shows
// through the console's panel. Any other colour, glyph pixels and the
// opaque cursor and selection cells, replaces the image pixel.
type RGBA struct {
	Img    *image.RGBA
	Scale  int
	Origin image.Point
	Alpha  uint8
}

// Size is the image area right and below Origin, in display pixels (the
// area divided by Scale, rounded down).
func (d *RGBA) Size() (int16, int16) {
	sc := d.scale()
	b := d.Img.Rect
	w := (b.Dx() - d.Origin.X) / sc
	h := (b.Dy() - d.Origin.Y) / sc
	return int16(max(0, min(w, 1<<15-1))), int16(max(0, min(h, 1<<15-1)))
}

// Display does nothing: the image is the display.
func (d *RGBA) Display() error { return nil }

// SetPixel paints the Scale×Scale block for display pixel (x, y).
func (d *RGBA) SetPixel(x, y int16, c color.RGBA) {
	sc := d.scale()
	x0 := d.Img.Rect.Min.X + d.Origin.X + int(x)*sc
	y0 := d.Img.Rect.Min.Y + d.Origin.Y + int(y)*sc
	blend := c == background
	for py := y0; py < y0+sc; py++ {
		for px := x0; px < x0+sc; px++ {
			if !(image.Point{X: px, Y: py}).In(d.Img.Rect) {
				continue
			}
			i := d.Img.PixOffset(px, py)
			if blend {
				blendPix(d.Img.Pix[i:i+4:i+4], c, d.Alpha)
			} else {
				d.Img.Pix[i], d.Img.Pix[i+1], d.Img.Pix[i+2], d.Img.Pix[i+3] = c.R, c.G, c.B, 255
			}
		}
	}
}

func (d *RGBA) scale() int { return max(1, d.Scale) }

// blendPix mixes c into the opaque pixel p with opacity a, in integers so
// the result is the same on every machine.
func blendPix(p []uint8, c color.RGBA, a uint8) {
	ia := 255 - uint32(a)
	p[0] = uint8((uint32(c.R)*uint32(a) + uint32(p[0])*ia + 127) / 255)
	p[1] = uint8((uint32(c.G)*uint32(a) + uint32(p[1])*ia + 127) / 255)
	p[2] = uint8((uint32(c.B)*uint32(a) + uint32(p[2])*ia + 127) / 255)
	p[3] = 255
}
