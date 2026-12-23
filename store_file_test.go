// Copyright (c) 2026 Neomantra Corp.

//go:build !js && !tinygo

package ntconsole

import (
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"testing"
)

func TestFileStoreRoundTripAndCap(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "hist")
	s := NewFileStore(path, 5)
	if got, err := s.Load(); err != nil || len(got) != 0 {
		t.Fatalf("Load missing file = (%q,%v)", got, err)
	}
	var all []string
	for i := 1; i <= 7; i++ {
		e := "cmd " + strconv.Itoa(i)
		all = append(all, e)
		if err := s.Append(e); err != nil {
			t.Fatal(err)
		}
	}
	want := all[2:]
	if got, err := s.Load(); err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("Load = (%q,%v), want %q", got, err, want)
	}
	// A fresh store on the same file sees the same entries and keeps capping.
	s2 := NewFileStore(path, 5)
	if err := s2.Append("cmd 8"); err != nil {
		t.Fatal(err)
	}
	want = append(want[1:], "cmd 8")
	if got, err := s2.Load(); err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("Load = (%q,%v), want %q", got, err, want)
	}
	// The file itself was compacted, not just truncated on read.
	data, _ := os.ReadFile(path)
	if n := len(splitLines(string(data))); n != 5 {
		t.Fatalf("file holds %d lines, want 5", n)
	}
}

func splitLines(s string) []string {
	var out []string
	start := 0
	for i := 0; i < len(s); i++ {
		if s[i] == '\n' {
			out = append(out, s[start:i])
			start = i + 1
		}
	}
	return out
}

func TestFileStoreUnwritablePath(t *testing.T) {
	// A regular file where the parent directory should be: MkdirAll fails.
	blocker := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(blocker, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	s := NewFileStore(filepath.Join(blocker, "sub", "hist"), 5)
	if err := s.Append("a"); err == nil {
		t.Fatal("Append to unwritable path returned nil error")
	}
	// A directory cannot be read. (Windows reports the path above as not
	// found, which is a history with nothing in it yet.)
	s = NewFileStore(t.TempDir(), 5)
	if _, err := s.Load(); err == nil {
		t.Fatal("Load from unreadable path returned nil error")
	}
	if err := s.Append("a"); err == nil {
		t.Fatal("Append to a directory returned nil error")
	}
	h, err := NewHistory(5, s)
	if err == nil || h == nil {
		t.Fatalf("NewHistory = (%v,%v), want usable history and error", h, err)
	}
}

// A file whose last line was left without its newline, by hand or by a write
// cut short, does not run it into the next entry.
func TestFileStoreAppendsToAnUnfinishedLine(t *testing.T) {
	path := filepath.Join(t.TempDir(), "hist")
	if err := os.WriteFile(path, []byte("one\ntwo"), 0o644); err != nil {
		t.Fatal(err)
	}
	s := NewFileStore(path, 0)
	for _, e := range []string{"three", "four"} {
		if err := s.Append(e); err != nil {
			t.Fatal(err)
		}
	}
	got, err := os.ReadFile(path)
	if want := "one\ntwo\nthree\nfour\n"; err != nil || string(got) != want {
		t.Errorf("file = %q, %v; want %q", got, err, want)
	}
}
