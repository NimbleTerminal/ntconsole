// Copyright (c) 2026 Neomantra Corp.

package blocks

import (
	"fmt"
	"strings"
	"testing"

	"nimbleterminal.dev/ntconsole"
)

// benchConsole is a console of 100×30 cells whose blocks hold n lines: jobs of
// a title and nine lines, one in eight long enough to wrap, a plain line after
// every four, and the last one running and open.
func benchConsole(b *testing.B, n int) (*Console, *Block) {
	b.Helper()
	c := newConOf(b, 100, 30, ntconsole.Options{LogMax: 2 * n})
	var last *Block
	for i := 0; i < n/10; i++ {
		last = c.Feed.Add(Info{Title: fmt.Sprintf("job %d", i%7), Note: "0.4 s", State: Done, Open: i%3 == 0})
		for j := range 9 {
			fmt.Fprintln(last, benchLine(i+j))
		}
		if i%4 == 3 {
			c.Log.Add(ntconsole.KindOutput, "the gate to the north is open")
		}
	}
	last.Update(func(i *Info) { i.State, i.Open = Running, true })
	return c, last
}

func benchLine(i int) string {
	if i%8 == 0 {
		return fmt.Sprint(i, strings.Repeat(" the gate to the north is open", 8))
	}
	return fmt.Sprint(i, " the gate to the north is open")
}

// benchSizes runs fn over few lines and many. The few fill the screen at every
// level of detail too, so that the two can be compared.
func benchSizes(b *testing.B, fn func(b *testing.B, c *Console, last *Block)) {
	for _, n := range []int{1000, 10000} {
		for d := range numDetails {
			b.Run(fmt.Sprintf("%v/%d", d, n), func(b *testing.B) {
				c, last := benchConsole(b, n)
				c.SetDetail(d)
				if n := len(c.Screen().Log); n != 29 {
					b.Fatalf("%d rows of 29", n)
				}
				b.ReportAllocs()
				fn(b, c, last)
			})
		}
	}
}

// A frame as a program draws it. The number of lines held should not matter.
func BenchmarkFrame(b *testing.B) {
	benchSizes(b, func(b *testing.B, c *Console, _ *Block) {
		th := ntconsole.DefaultTermTheme()
		for b.Loop() {
			ntconsole.RenderTerm(c.Screen(), 100, 30, th)
		}
	})
}

// A line written to the block that is running, and the frame that shows it.
func BenchmarkWrite(b *testing.B) {
	benchSizes(b, func(b *testing.B, c *Console, last *Block) {
		line := []byte(benchLine(1) + "\n")
		for b.Loop() {
			_, _ = last.Write(line)
			c.Screen()
		}
	})
}
