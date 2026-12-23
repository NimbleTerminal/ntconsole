// Copyright (c) 2026 Neomantra Corp.

//go:build !js && !tinygo

package ntconsole

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// The history a session leaves in its file is the history the next one
// starts with, whatever was entered and whatever the file held before.
func FuzzHistoryFile(f *testing.F) {
	f.Add("", "one\x00two\x00two\x00 three ", uint8(2))
	f.Add("old\r\n\n older", "a\r\nb\x00\r\x00\x01", uint8(0))
	for _, s := range hostile {
		f.Add(s, s+"\x00x\x00"+s, uint8(4))
	}
	f.Fuzz(func(t *testing.T, held, entered string, most uint8) {
		path := filepath.Join(t.TempDir(), "sub", "history")
		if held != "" {
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte(held), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		h, err := NewHistory(int(most), NewFileStore(path, int(most)))
		if err != nil {
			t.Fatal(err)
		}
		for _, s := range strings.SplitN(entered, "\x00", 12) {
			if err := h.Add(s); err != nil {
				t.Fatal(err)
			}
		}
		next, err := NewHistory(int(most), NewFileStore(path, int(most)))
		if err != nil {
			t.Fatal(err)
		}
		if got, want := next.Entries(), h.Entries(); !slices.Equal(got, want) {
			t.Fatalf("file %q, entered %q, at most %d: the next session has %q, this one %q", held, entered, most, got, want)
		}
	})
}
