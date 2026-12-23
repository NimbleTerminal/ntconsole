// Copyright (c) 2026 Neomantra Corp.

package tinyconsole

import (
	"fmt"
	"image"
	"testing"

	"nimbleterminal.dev/ntconsole"
)

// A console drawn over the top of a 1280×720 picture, at twice its size: the
// same one again, and one whose log moves up a line every frame.
func BenchmarkDraw(b *testing.B) {
	for _, moving := range []bool{false, true} {
		b.Run(map[bool]string{false: "still", true: "moving"}[moving], func(b *testing.B) {
			m, err := ntconsole.New(ntconsole.Options{Prompt: "> ", LogMax: 100})
			if err != nil {
				b.Fatal(err)
			}
			for i := range 100 {
				m.Log.Add(ntconsole.Kind(i%4), fmt.Sprint(i, " the gate to the north is open"))
			}
			img := image.NewRGBA(image.Rect(0, 0, 1280, 720))
			rect := image.Rect(0, 0, 1280, 360)
			b.ReportAllocs()
			for i := 0; b.Loop(); i++ {
				if moving {
					m.Log.Add(ntconsole.KindOutput, fmt.Sprint(i, " the gate to the north is open"))
				}
				if err := Draw(img, rect, m.Screen(), 2, 200); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
