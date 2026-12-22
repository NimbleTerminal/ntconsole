// Copyright (c) 2026 Neomantra Corp.

package main

import (
	"bytes"
	"os"
	"strings"
	"testing"
)

// TestCommittedGlyphsCurrent regenerates the Tiny5 Mono table and compares
// it with the committed file, byte for byte.
func TestCommittedGlyphsCurrent(t *testing.T) {
	src, err := os.ReadFile("../../fonts/Tiny5Mono.bdf")
	if err != nil {
		t.Fatal(err)
	}
	first, err := generate(bytes.NewReader(src), "fonts/Tiny5Mono.bdf")
	if err != nil {
		t.Fatal(err)
	}
	again, err := generate(bytes.NewReader(src), "fonts/Tiny5Mono.bdf")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(first, again) {
		t.Fatal("two runs of the converter differ")
	}
	committed, err := os.ReadFile("../../tiny5mono_glyphs.go")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(first, committed) {
		t.Fatal("tiny5mono_glyphs.go is stale; run go generate ./tinyconsole in ntconsole")
	}
}

const tinyBDF = "STARTFONT 2.1\r\n" +
	"FONT_ASCENT 3\r\nFONT_DESCENT 1\r\n" +
	// Out of rune order, to be sorted.
	"STARTCHAR B\nENCODING 66\nDWIDTH 6 0\nBBX 2 2 4 -1\nBITMAP\nC0\n40\nENDCHAR\n" +
	// Taller than the cell: the top row is clipped.
	"STARTCHAR A\nENCODING 65\nDWIDTH 6 0\nBBX 1 5 0 -1\nBITMAP\n80\n80\n80\n80\n80\nENDCHAR\n" +
	// Wrong advance, outside the subset, unencoded: all skipped.
	"STARTCHAR C\nENCODING 67\nDWIDTH 0 0\nBBX 1 1 0 0\nBITMAP\n80\nENDCHAR\n" +
	"STARTCHAR K\nENCODING 12354\nDWIDTH 6 0\nBBX 1 1 0 0\nBITMAP\n80\nENDCHAR\n" +
	"STARTCHAR U\nENCODING -1\nDWIDTH 6 0\nBBX 1 1 0 0\nBITMAP\n80\nENDCHAR\n" +
	"ENDFONT\n"

func TestGenerateTiny(t *testing.T) {
	got, err := generate(strings.NewReader(tinyBDF), "tiny.bdf")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"tiny5Height = 4\n",
		"// tiny5Glyphs holds 2 glyphs",
		`"\x00\x41\x80\x80\x80\x80" + // U+0041 A` + "\n",
		`"\x00\x42\x00\x00\x0c\x04" // U+0042 B` + "\n",
	} {
		if !strings.Contains(string(got), want) {
			t.Errorf("output lacks %q:\n%s", want, got)
		}
	}
}

func TestGenerateErrors(t *testing.T) {
	for name, bdf := range map[string]string{
		"no ascent":  "STARTCHAR A\nENCODING 65\nDWIDTH 6 0\nBBX 1 1 0 0\nBITMAP\n80\nENDCHAR\n",
		"short rows": "FONT_ASCENT 3\nFONT_DESCENT 1\nSTARTCHAR A\nENCODING 65\nDWIDTH 6 0\nBBX 1 2 0 0\nBITMAP\n80\nENDCHAR\n",
		"bad hex":    "FONT_ASCENT 3\nFONT_DESCENT 1\nSTARTCHAR A\nENCODING 65\nDWIDTH 6 0\nBBX 1 1 0 0\nBITMAP\nZZ\nENDCHAR\n",
		"twice":      "FONT_ASCENT 3\nFONT_DESCENT 1\nSTARTCHAR A\nENCODING 65\nDWIDTH 6 0\nBBX 0 0 0 0\nBITMAP\nENDCHAR\nSTARTCHAR A\nENCODING 65\nDWIDTH 6 0\nBBX 0 0 0 0\nBITMAP\nENDCHAR\n",
		"empty":      "FONT_ASCENT 3\nFONT_DESCENT 1\n",
	} {
		if _, err := generate(strings.NewReader(bdf), "x.bdf"); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}
