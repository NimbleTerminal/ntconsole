// Copyright (c) 2026 Neomantra Corp.

package ntconsole

import (
	"errors"
	"reflect"
	"testing"
)

func newTestHistory(t *testing.T, entries ...string) *History {
	t.Helper()
	h, err := NewHistory(100, NewMemoryStore())
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if err := h.Add(e); err != nil {
			t.Fatal(err)
		}
	}
	return h
}

func TestHistoryNavKeepsDraft(t *testing.T) {
	h := newTestHistory(t, "dra", "drb")
	steps := []struct {
		name string
		got  func() (string, bool)
		want string
		ok   bool
	}{
		{"prev1", func() (string, bool) { return h.Prev("dr") }, "drb", true},
		{"prev2", func() (string, bool) { return h.Prev("ignored") }, "dra", true},
		{"prev oldest", func() (string, bool) { return h.Prev("ignored") }, "dra", false},
		{"next1", h.Next, "drb", true},
		{"next draft", h.Next, "dr", true},
		{"next past", h.Next, "", false},
	}
	for _, s := range steps {
		if got, ok := s.got(); got != s.want || ok != s.ok {
			t.Fatalf("%s: got (%q,%v), want (%q,%v)", s.name, got, ok, s.want, s.ok)
		}
	}
	// ResetNav starts over from the newest entry with a fresh draft.
	h.Prev("x")
	h.Prev("x")
	h.ResetNav()
	if got, ok := h.Prev("d"); got != "drb" || !ok {
		t.Fatalf("after ResetNav Prev = (%q,%v)", got, ok)
	}
	if got, _ := h.Next(); got != "d" {
		t.Fatalf("draft after ResetNav = %q, want d", got)
	}
}

func TestHistoryNavPrefix(t *testing.T) {
	h := newTestHistory(t, "/load a", "/time", "/Load b", "/load c", "hello")
	steps := []struct {
		name string
		got  func() (string, bool)
		want string
		ok   bool
	}{
		{"prev newest match", func() (string, bool) { return h.Prev("/load") }, "/load c", true},
		{"prev skips others", func() (string, bool) { return h.Prev("ignored") }, "/load a", true},
		{"prev oldest match", func() (string, bool) { return h.Prev("ignored") }, "/load a", false},
		{"next match", h.Next, "/load c", true},
		{"next draft", h.Next, "/load", true},
		{"next past", h.Next, "", false},
	}
	for _, s := range steps {
		if got, ok := s.got(); got != s.want || ok != s.ok {
			t.Fatalf("%s: got (%q,%v), want (%q,%v)", s.name, got, ok, s.want, s.ok)
		}
	}
	// No entry starts with the draft: it stays, and Next has nothing.
	h.ResetNav()
	if got, ok := h.Prev("/zz"); got != "/zz" || ok {
		t.Fatalf("Prev no match = (%q,%v)", got, ok)
	}
	if got, ok := h.Next(); got != "" || ok {
		t.Fatalf("Next after no match = (%q,%v)", got, ok)
	}
	// Case-sensitive: "/L" finds only "/Load b".
	h.ResetNav()
	if got, ok := h.Prev("/L"); got != "/Load b" || !ok {
		t.Fatalf("Prev /L = (%q,%v)", got, ok)
	}
	if got, ok := h.Prev(""); got != "/Load b" || ok {
		t.Fatalf("Prev /L again = (%q,%v)", got, ok)
	}
}

func TestHistoryNavEmpty(t *testing.T) {
	h := newTestHistory(t)
	if got, ok := h.Prev("d"); got != "d" || ok {
		t.Fatalf("Prev on empty = (%q,%v)", got, ok)
	}
	if got, ok := h.Next(); got != "" || ok {
		t.Fatalf("Next on empty = (%q,%v)", got, ok)
	}
}

func TestHistoryDedupe(t *testing.T) {
	h := newTestHistory(t, "x", "x", "", "  ", "y", "x")
	if want := []string{"x", "y", "x"}; !reflect.DeepEqual(h.Entries(), want) {
		t.Fatalf("entries = %q, want %q", h.Entries(), want)
	}
}

func TestHistoryAddFlattensLineBreaks(t *testing.T) {
	s := NewMemoryStore()
	h, _ := NewHistory(10, s)
	h.Add("one\r\ntwo\nthree")
	h.Add("\n")
	want := []string{"one two three"}
	if !reflect.DeepEqual(h.Entries(), want) {
		t.Fatalf("entries = %q, want %q", h.Entries(), want)
	}
	if got, _ := s.Load(); !reflect.DeepEqual(got, want) {
		t.Fatalf("stored = %q, want %q", got, want)
	}
}

func TestHistoryCap(t *testing.T) {
	s := NewMemoryStore()
	for _, e := range []string{"a", "b", "c", "d"} {
		s.Append(e)
	}
	h, err := NewHistory(3, s)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"b", "c", "d"}; !reflect.DeepEqual(h.Entries(), want) {
		t.Fatalf("loaded = %q, want %q", h.Entries(), want)
	}
	h.Add("e")
	if want := []string{"c", "d", "e"}; !reflect.DeepEqual(h.Entries(), want) {
		t.Fatalf("after add = %q, want %q", h.Entries(), want)
	}
}

func TestHistorySearch(t *testing.T) {
	h := newTestHistory(t, "/load nightly", "/open 3", "/load standard")
	e, i, ok := h.Search("load", len(h.Entries()))
	if !ok || e != "/load standard" || i != 2 {
		t.Fatalf("first = (%q,%d,%v)", e, i, ok)
	}
	e, i, ok = h.Search("load", i)
	if !ok || e != "/load nightly" || i != 0 {
		t.Fatalf("second = (%q,%d,%v)", e, i, ok)
	}
	if _, _, ok = h.Search("load", i); ok {
		t.Fatal("search past oldest matched")
	}
	if _, _, ok = h.Search("", 3); ok {
		t.Fatal("empty query matched")
	}
	if _, _, ok = h.Search("nope", 99); ok {
		t.Fatal("missing query matched")
	}
}

type failStore struct{ err error }

func (f failStore) Load() ([]string, error) { return nil, f.err }
func (f failStore) Append(string) error     { return f.err }

func TestHistoryStoreErrors(t *testing.T) {
	boom := errors.New("boom")
	h, err := NewHistory(10, failStore{boom})
	if err != boom {
		t.Fatalf("NewHistory err = %v, want boom", err)
	}
	if h == nil || len(h.Entries()) != 0 {
		t.Fatal("history not usable after load error")
	}
	if err := h.Add("a"); err != boom {
		t.Fatalf("Add err = %v, want boom", err)
	}
	if got, ok := h.Prev(""); got != "a" || !ok {
		t.Fatalf("Prev = (%q,%v), want a", got, ok)
	}
}
