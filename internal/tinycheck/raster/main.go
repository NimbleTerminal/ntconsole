// Copyright (c) 2026 Neomantra Corp.

// Command raster exists only so `tinygo build -target wasm` has a main
// package to compile: TinyGo cannot build a library package on its own. It
// draws a console Screen with tinyconsole (TinyBubbles, in the Tiny5 Mono
// font) over an image, so the raster renderer and the font table stay
// TinyGo-clean. The core check, ../, stays
// TinyBubbles-free. It is never run or shipped.
package main

import (
	"image"

	"nimbleterminal.dev/ntconsole"
	"nimbleterminal.dev/ntconsole/tinyconsole"
	"nimbleterminal.dev/tinybubbles"
)

func main() {
	s := ntconsole.Screen{
		Log:       []ntconsole.Line{{{Text: "ok", Role: ntconsole.RoleAccent}}},
		Following: true,
		Prompt:    ntconsole.Line{{Text: "> hi", Role: ntconsole.RolePrompt}},
		Cursor:    4,
	}
	img := image.NewRGBA(image.Rect(0, 0, 96, 48))
	err := tinyconsole.Draw(img, img.Rect, s, 1, 200)
	buf := tinybubbles.NewBuffer(16, 4)
	tinyconsole.Fill(buf, s, tinyconsole.Tiny5Mono()) // Draw's font, too
	frame := &ntconsole.Frame{Title: "console"}
	err2 := tinyconsole.DrawFramed(img, img.Rect, s, 1, 200, frame) // the box glyphs, too
	tinyconsole.FillFramed(buf, s, tinyconsole.Tiny5Mono(), frame)
	println(err == nil, err2 == nil, img.Pix[0], buf.At(0, 3).Rune)
}
