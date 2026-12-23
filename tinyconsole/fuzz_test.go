// Copyright (c) 2026 Neomantra Corp.

package tinyconsole

import (
	"bytes"
	"image"
	"strings"
	"testing"

	"nimbleterminal.dev/ntconsole"
)

// Draw paints inside its rectangle only, wherever that is, and the same
// screen the same way every time.
func FuzzDraw(f *testing.F) {
	f.Add("hello\nworld", "say hi", int8(0), int8(0), uint8(96), uint8(64), uint8(1), uint8(200), uint8(1))
	f.Add("日本語 e\u0301 👩‍👩‍👧 ─│╭", "\xff\t\u009b", int8(-9), int8(5), uint8(200), uint8(80), uint8(2), uint8(0), uint8(3))
	f.Add("\u202e·—→", "", int8(90), int8(60), uint8(7), uint8(9), uint8(0), uint8(255), uint8(0))
	f.Fuzz(func(t *testing.T, log, prompt string, x, y int8, w, h, scale, alpha, flags uint8) {
		s := ntconsole.Screen{Following: flags&4 == 0, Prompt: ntconsole.Line{{Text: "> "}, {Text: prompt}}, Cursor: 2 + len(prompt)}
		for _, l := range strings.SplitN(log, "\n", 20) {
			s.Log = append(s.Log, ntconsole.Line{{Text: l, Role: ntconsole.RoleEcho}})
		}
		var frame *ntconsole.Frame
		if flags&1 != 0 {
			frame = &ntconsole.Frame{Title: prompt, Dim: flags&2 != 0}
		}
		rect := image.Rect(int(x), int(y), int(x)+int(w), int(y)+int(h))
		draw := func() *image.RGBA {
			img := image.NewRGBA(image.Rect(0, 0, 120, 80))
			for i := range img.Pix {
				img.Pix[i] = 0x55
			}
			if err := DrawFramed(img, rect, s, int(scale)%5, alpha, frame); err != nil {
				t.Fatal(err)
			}
			return img
		}
		img := draw()
		for py := range 80 {
			for px := range 120 {
				if i := img.PixOffset(px, py); !(image.Point{X: px, Y: py}).In(rect) && !bytes.Equal(img.Pix[i:i+4], []byte{0x55, 0x55, 0x55, 0x55}) {
					t.Fatalf("(%d,%d) is painted, outside %v", px, py, rect)
				}
			}
		}
		if !bytes.Equal(img.Pix, draw().Pix) {
			t.Fatal("drawn again, it is different")
		}
	})
}
