// Copyright (c) 2026 Neomantra Corp.

package ntconsole

import (
	"reflect"
	"strings"
	"testing"
)

func texts(cands []Candidate) []string {
	var out []string
	for _, c := range cands {
		out = append(out, c.Text)
	}
	return out
}

func completionRegistry(t *testing.T) *Registry {
	t.Helper()
	r := NewRegistry()
	run := func(*Ctx, Invocation) error { return nil }
	for _, c := range []Command{
		{Name: "load", Aliases: []string{"Ld", "loadup"}, Summary: "load a document", Run: run,
			Complete: func(args []string, partial string) []Candidate {
				if len(args) > 0 {
					return []Candidate{{Text: "second-" + args[0]}}
				}
				return []Candidate{{Text: "nightly"}, {Text: "standard"}}
			}},
		{Name: "quit", Summary: "leave", Run: run},
		{Name: "LOG", Run: run},
	} {
		if err := r.Register(c); err != nil {
			t.Fatal(err)
		}
	}
	return r
}

func TestRegistryCompleteCommands(t *testing.T) {
	r := completionRegistry(t)
	start, cands := r.Complete("lo", 2)
	if start != 0 {
		t.Errorf("start = %d, want 0", start)
	}
	if want := []string{"load", "loadup", "LOG"}; !reflect.DeepEqual(texts(cands), want) {
		t.Errorf("got %q, want %q", texts(cands), want)
	}
	if cands[1].Note != "load a document" {
		t.Errorf("note = %q", cands[1].Note)
	}
	// Aliases match too, case-insensitively.
	if _, cands := r.Complete("L", 1); !reflect.DeepEqual(texts(cands), []string{"Ld", "load", "loadup", "LOG"}) {
		t.Errorf("L: got %q", texts(cands))
	}
	// Empty line lists everything; leading blanks move start.
	if _, cands := r.Complete("", 0); len(cands) != 7 {
		t.Errorf("empty: got %q", texts(cands))
	}
	if start, cands := r.Complete("  qu", 4); start != 2 || !reflect.DeepEqual(texts(cands), []string{"quit"}) {
		t.Errorf("leading blanks: %d %q", start, texts(cands))
	}
	// Only the text before the cursor counts.
	if _, cands := r.Complete("qu", 1); len(cands) != 1 || cands[0].Text != "quit" {
		t.Errorf("cursor 1: got %q", texts(cands))
	}
	if _, cands := r.Complete("zzz", 3); len(cands) != 0 {
		t.Errorf("zzz: got %q", texts(cands))
	}
}

func TestRegistryCompleteArgs(t *testing.T) {
	r := completionRegistry(t)
	start, cands := r.Complete("load s", 6)
	if start != 5 || !reflect.DeepEqual(texts(cands), []string{"standard"}) {
		t.Errorf("load s: %d %q", start, texts(cands))
	}
	// Alias resolves to the command; empty partial offers everything.
	start, cands = r.Complete("LD ", 3)
	if start != 3 || !reflect.DeepEqual(texts(cands), []string{"nightly", "standard"}) {
		t.Errorf("LD : %d %q", start, texts(cands))
	}
	// Earlier arguments reach Complete, quoted ones unquoted. What it gives
	// back is quoted when it is not one word.
	start, cands = r.Complete(`load "a b" `, 11)
	if start != 11 || !reflect.DeepEqual(texts(cands), []string{`"second-a b"`}) {
		t.Errorf("quoted: %d %q", start, texts(cands))
	}
	// A partial inside an open quote starts at the quote.
	start, cands = r.Complete(`load "sta`, 9)
	if start != 5 || len(cands) != 0 {
		t.Errorf("open quote: %d %q", start, texts(cands))
	}
	// Unknown command, no Complete, bad earlier quote: nothing.
	for _, line := range []string{"nope x", "quit x", `load "oops x`} {
		if _, cands := r.Complete(line, len(line)); len(cands) != 0 {
			t.Errorf("%q: got %q", line, texts(cands))
		}
	}
	// Cursor clamps.
	if _, cands := r.Complete("load s", 99); len(cands) != 1 {
		t.Errorf("cursor 99: got %q", texts(cands))
	}
	if start, _ := r.Complete("load s", -3); start != 0 {
		t.Errorf("cursor -3: start %d", start)
	}
}

func TestRegistryImplementsCompleter(t *testing.T) {
	var _ Completer = NewRegistry()
}

func TestCommonPrefix(t *testing.T) {
	c := func(ts ...string) []Candidate {
		var out []Candidate
		for _, s := range ts {
			out = append(out, Candidate{Text: s})
		}
		return out
	}
	cases := []struct {
		in   []Candidate
		want string
	}{
		{nil, ""},
		{c("load"), "load"},
		{c("load", "loadup", "log"), "lo"},
		{c("abc", "xyz"), ""},
		{c("same", "same"), "same"},
		{c("a", ""), ""},
		{c("héllo", "hélp"), "hél"},
		// Never split a rune: é is C3 A9, è is C3 A8.
		{c("café", "cafè"), "caf"},
	}
	for _, tc := range cases {
		if got := CommonPrefix(tc.in); got != tc.want {
			t.Errorf("CommonPrefix(%q) = %q, want %q", texts(tc.in), got, tc.want)
		}
	}
}

// A candidate that is not one word as typed is inserted quoted, so that the
// command gets it as one argument.
func TestRegistryCompleteQuotes(t *testing.T) {
	r := NewRegistry()
	places := []Candidate{{Text: "New Folder"}, {Text: "O'Brien"}, {Text: `6" pipe`}, {Text: "Newsletter"}, {Text: `"Old Files"`}}
	complete := func([]string, string) []Candidate { return places }
	run := func(*Ctx, Invocation) error { return nil }
	_ = r.Register(Command{Name: "go", Complete: complete, Run: run})
	_ = r.Register(Command{Name: "say", RawArgs: true, Complete: complete, Run: run})
	for _, tc := range []struct {
		line string
		want []string
	}{
		{"go New", []string{`"New Folder"`, "Newsletter"}},
		{`go "New`, []string{`"New Folder"`}},
		{`go "new f`, []string{`"New Folder"`}},
		{"go O'B", []string{`"O'Brien"`}},
		{"go 6", []string{`"6\" pipe"`}},
		{`go "Old`, []string{`"Old Files"`}}, // the command quoted it itself
		{"say New", []string{"New Folder", "Newsletter"}},
		{"say don't go to New", []string{"New Folder", "Newsletter"}},
	} {
		start, cands := r.Complete(tc.line, len(tc.line))
		if !reflect.DeepEqual(texts(cands), tc.want) {
			t.Errorf("%q: got %q, want %q", tc.line, texts(cands), tc.want)
			continue
		}
		if strings.HasPrefix(tc.line, "say") {
			continue
		}
		args, err := Split(tc.line[:start] + cands[0].Text)
		if err != nil || len(args) != 2 {
			t.Errorf("%q: inserting %q gives %q, %v", tc.line, cands[0].Text, args, err)
		}
	}
	if _, cands := r.Complete("go New", 6); cands[0].Display != "New Folder" {
		t.Errorf("display = %q, want it without quotes", cands[0].Display)
	}
}
