// Copyright (c) 2026 Neomantra Corp.

package ntconsole

import (
	"fmt"
	"strings"
	"testing"
)

// The benchmarks time what a host pays for: a frame, a key, a line of output.
// See "Benchmarks" in AGENTS.md.

// benchModel is a console after a while: a full log, one line in eight long
// enough to wrap, and many commands.
func benchModel(b *testing.B) *Model {
	b.Helper()
	m, err := New(Options{Prompt: "> ", Slash: true, LogMax: 1000})
	if err != nil {
		b.Fatal(err)
	}
	for i := range 200 {
		err := m.Registry.Register(Command{
			Name: fmt.Sprintf("command%d", i), Usage: "NAME [VALUE]", Summary: "does one of the things a game does",
			Complete: func([]string, string) []Candidate {
				return []Candidate{{Text: "north"}, {Text: "north east", Note: "a note"}, {Text: "south"}}
			},
			Run: func(*Ctx, Invocation) error { return nil },
		})
		if err != nil {
			b.Fatal(err)
		}
	}
	for i := range 1000 {
		m.Log.Add(Kind(i%4), benchLine(i))
	}
	m.SetSize(100, 30, nil)
	return m
}

func benchLine(i int) string {
	if i%8 == 0 {
		return fmt.Sprint(i, strings.Repeat(" the gate to the north is open", 8))
	}
	return fmt.Sprint(i, " the gate to the north is open")
}

// A frame as a host draws it, 100 cells by 30.
func BenchmarkFrame(b *testing.B) {
	for _, bc := range []struct {
		name  string
		frame *Frame
		setup func(m *Model)
	}{
		{"following", nil, func(*Model) {}},
		{"framed", &Frame{Title: "console"}, func(*Model) {}},
		{"scrolled", nil, func(m *Model) {
			for range 10 {
				m.Update(Key{Code: KeyPgUp})
			}
		}},
		{"menu", nil, func(m *Model) { m.Update(Key{Code: '/', Text: "/"}) }},
		{"selected", nil, func(m *Model) {
			s := m.Screen()
			m.Mouse(Mouse{Action: MousePress, X: 5, Y: 5}, s, 100, 30, nil)
			m.Mouse(Mouse{Action: MouseDrag, X: 50, Y: 20}, s, 100, 30, nil)
			if !m.HasSelection() {
				b.Fatal("nothing is selected")
			}
		}},
	} {
		b.Run(bc.name, func(b *testing.B) {
			m, th := benchModel(b), DefaultTermTheme()
			m.SetSize(100, 30, bc.frame)
			bc.setup(m)
			b.ReportAllocs()
			for b.Loop() {
				RenderTermFramed(m.Screen(), 100, 30, th, bc.frame)
			}
		})
	}
}

// A character typed and taken back: in a plain line, and in a command's name,
// which filters the menu.
func BenchmarkType(b *testing.B) {
	for _, bc := range []struct{ name, line string }{{"text", "say hello to the "}, {"menu", "/comman"}} {
		b.Run(bc.name, func(b *testing.B) {
			m := benchModel(b)
			m.Update(Key{Paste: true, Text: bc.line})
			b.ReportAllocs()
			for b.Loop() {
				m.Update(Key{Code: 'd', Text: "d"})
				m.Update(Key{Code: KeyBackspace})
			}
		})
	}
}

// A page up and a page down, in the middle of a log that wraps.
func BenchmarkScroll(b *testing.B) {
	m := benchModel(b)
	for range 10 {
		m.Update(Key{Code: KeyPgUp})
	}
	b.ReportAllocs()
	for b.Loop() {
		m.Update(Key{Code: KeyPgUp})
		m.Update(Key{Code: KeyPgDown})
	}
}

func BenchmarkComplete(b *testing.B) {
	m := benchModel(b)
	for _, bc := range []struct{ name, line string }{{"name", "command1"}, {"argument", `command1 "north e`}} {
		b.Run(bc.name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				if _, cs := m.Registry.Complete(bc.line, len(bc.line)); len(cs) == 0 {
					b.Fatal("no candidates")
				}
			}
		})
	}
}

func BenchmarkSplit(b *testing.B) {
	b.ReportAllocs()
	for b.Loop() {
		if _, err := Split(`open "the north gate" with\ care 'and a key' 12 34`); err != nil {
			b.Fatal(err)
		}
	}
}

// A line added to a full log: plain, and as a program with colours writes it.
func BenchmarkLog(b *testing.B) {
	for _, bc := range []struct{ name, line string }{
		{"plain", "the gate to the north is open, and the lights are on"},
		{"coloured", "the \x1b[32mgate\x1b[m to the \x1b[1mnorth\x1b[m is\topen, and the lights are on\r"},
	} {
		b.Run("add/"+bc.name, func(b *testing.B) {
			l := benchModel(b).Log
			b.ReportAllocs()
			for b.Loop() {
				l.Add(KindOutput, bc.line)
			}
		})
		b.Run("write/"+bc.name, func(b *testing.B) {
			w, line := benchModel(b).Log.Writer(KindOutput), []byte(bc.line+"\n")
			b.ReportAllocs()
			for b.Loop() {
				_, _ = w.Write(line)
			}
		})
	}
}
