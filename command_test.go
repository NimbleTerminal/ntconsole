// Copyright (c) 2026 Neomantra Corp.

package ntconsole

import (
	"bytes"
	"errors"
	"io"
	"reflect"
	"strings"
	"testing"
)

func TestSplit(t *testing.T) {
	got, err := Split(`load "a b" c\ d`)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"load", "a b", "c d"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
	cases := []struct {
		in   string
		want []string
	}{
		{``, nil},
		{`   `, nil},
		{`a   b`, []string{"a", "b"}},
		{`'a "b" \c'`, []string{`a "b" \c`}},
		{`"a \"b\""`, []string{`a "b"`}},
		{`x "" y`, []string{"x", "", "y"}},
		{`a"b c"d`, []string{"ab cd"}},
	}
	for _, c := range cases {
		got, err := Split(c.in)
		if err != nil || !reflect.DeepEqual(got, c.want) {
			t.Errorf("Split(%q) = %q, %v; want %q", c.in, got, err, c.want)
		}
	}
	for _, bad := range []string{`x "y`, `x 'y`, `x\`} {
		if _, err := Split(bad); err == nil {
			t.Errorf("Split(%q): want error", bad)
		}
	}
}

func loadCommand(got *Invocation) Command {
	return Command{
		Name: "load", Aliases: []string{"ld"}, Usage: "load NAME",
		Summary: "load a document", Help: "Loads a named file.", Group: "file",
		Run: func(ctx *Ctx, inv Invocation) error { *got = inv; return nil },
	}
}

func TestRegistryDispatch(t *testing.T) {
	r := NewRegistry()
	var got Invocation
	if err := r.Register(loadCommand(&got)); err != nil {
		t.Fatal(err)
	}
	if err := r.Dispatch(&Ctx{}, "LD standard"); err != nil {
		t.Fatal(err)
	}
	want := Invocation{Name: "load", Raw: "LD standard", ArgLine: "standard", Args: []string{"standard"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}

	err := r.Dispatch(&Ctx{}, "nope now")
	if err == nil || !strings.Contains(err.Error(), "unknown command") || !strings.Contains(err.Error(), "help") {
		t.Fatalf("unknown: %v", err)
	}

	if err := r.Dispatch(&Ctx{}, "   "); err != nil {
		t.Fatalf("blank line: %v", err)
	}
	if err := r.Dispatch(&Ctx{}, `load "oops`); err == nil {
		t.Fatal("bad quote: want error")
	}

	boom := errors.New("boom")
	_ = r.Register(Command{Name: "fail", Run: func(*Ctx, Invocation) error { return boom }})
	if err := r.Dispatch(&Ctx{}, "fail"); err != boom {
		t.Fatalf("command error not passed through: %v", err)
	}

	ran := false
	reason := "nothing is open"
	_ = r.Register(Command{
		Name:     "zoom",
		Disabled: func() string { return reason },
		Run:      func(*Ctx, Invocation) error { ran = true; return nil },
	})
	err = r.Dispatch(&Ctx{}, "zoom 2")
	if err == nil || !strings.Contains(err.Error(), reason) || ran {
		t.Fatalf("disabled: err=%v ran=%v", err, ran)
	}
	reason = ""
	if err := r.Dispatch(&Ctx{}, "zoom 2"); err != nil || !ran {
		t.Fatalf("enabled: err=%v ran=%v", err, ran)
	}
}

// Parse says what Dispatch would run, and runs nothing.
func TestRegistryParse(t *testing.T) {
	r := NewRegistry()
	run := func(*Ctx, Invocation) error { t.Error("Parse ran a command"); return nil }
	if err := errors.Join(
		r.Register(Command{Name: "load", Aliases: []string{"ld"}, Run: run}),
		r.Register(Command{Name: "say", RawArgs: true, Run: run}),
		r.Register(Command{Name: "off", Disabled: func() string { t.Error("Parse asked Disabled"); return "no" }, Run: run}),
	); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		line, command string // "" for a nil command
		want          Invocation
		err           string
	}{
		{line: ""},
		{line: " \t\u00a0\r\n"},
		{line: " LD\t'two words' x\u0085", command: "load",
			want: Invocation{Name: "load", Raw: "LD\t'two words' x", ArgLine: "'two words' x", Args: []string{"two words", "x"}}},
		{line: "say it's\n\"me\"", command: "say",
			want: Invocation{Name: "say", Raw: "say it's\n\"me\"", ArgLine: "it's\n\"me\"", Args: []string{"it's", `"me"`}}},
		{line: "off", command: "off", want: Invocation{Name: "off", Raw: "off"}},
		{line: `ld "oops`, command: "load",
			want: Invocation{Name: "load", Raw: `ld "oops`, ArgLine: `"oops`}, err: `unterminated " quote`},
		{line: `NoPe "oops`, want: Invocation{Name: "nope", Raw: `NoPe "oops`, ArgLine: `"oops`}, err: `unknown command "NoPe" — try help`},
	} {
		c, inv, err := r.Parse(tc.line)
		name, got := "", ""
		if c != nil {
			name = c.Name
		}
		if err != nil {
			got = err.Error()
		}
		if name != tc.command || got != tc.err || !reflect.DeepEqual(inv, tc.want) {
			t.Errorf("Parse(%q) = %q, %#v, %q; want %q, %#v, %q", tc.line, name, inv, got, tc.command, tc.want, tc.err)
		}
	}
}

// Of what is wrong with a line Dispatch says first that the command is unknown,
// then that it is unavailable, and then that a quote is open.
func TestDispatchErrorOrder(t *testing.T) {
	r := NewRegistry()
	reason := "nothing is open"
	if err := r.Register(Command{
		Name:     "zoom",
		Disabled: func() string { return reason },
		Run:      func(*Ctx, Invocation) error { return nil },
	}); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ line, reason, want string }{
		{`nope "`, "nothing is open", `unknown command "nope" — try help`},
		{`zoom "`, "nothing is open", "zoom is unavailable: nothing is open"},
		{`zoom "`, "", `unterminated " quote`},
	} {
		reason = tc.reason
		if err := r.Dispatch(&Ctx{}, tc.line); err == nil || err.Error() != tc.want {
			t.Errorf("Dispatch(%q) = %v, want %q", tc.line, err, tc.want)
		}
	}
}

func TestRegistryRegisterClash(t *testing.T) {
	r := NewRegistry()
	run := func(*Ctx, Invocation) error { return nil }
	if err := r.Register(Command{Name: "load", Aliases: []string{"ld"}, Run: run}); err != nil {
		t.Fatal(err)
	}
	bad := []Command{
		{Name: "", Run: run},
		{Name: "has space", Run: run},
		{Name: "load", Run: run},
		{Name: "LOAD", Run: run},
		{Name: "other", Aliases: []string{"Load"}, Run: run},
		{Name: "ld", Run: run},
		{Name: "other", Aliases: []string{"LD"}, Run: run},
		{Name: "help", Run: run},
		{Name: "x", Aliases: []string{"y", "Y"}, Run: run},
		{Name: "x", Aliases: []string{"X"}, Run: run},
	}
	for _, c := range bad {
		if err := r.Register(c); err == nil {
			t.Errorf("Register(%+v): want error", c)
		}
	}
	// A rejected registration leaves nothing behind.
	if _, ok := r.Lookup("other"); ok {
		t.Error("rejected command was registered")
	}
	if _, ok := r.Lookup("x"); ok {
		t.Error("rejected command was registered")
	}
	if c, ok := r.Lookup("LD"); !ok || c.Name != "load" {
		t.Errorf("Lookup(LD) = %v, %v", c, ok)
	}
}

func TestCommandsSorted(t *testing.T) {
	r := NewRegistry()
	run := func(*Ctx, Invocation) error { return nil }
	_ = r.Register(Command{Name: "zeta", Group: "b", Run: run})
	_ = r.Register(Command{Name: "alpha", Group: "b", Run: run})
	_ = r.Register(Command{Name: "mid", Group: "a", Run: run})
	var names []string
	for _, c := range r.Commands() {
		names = append(names, c.Group+"/"+c.Name)
	}
	want := []string{"a/mid", "b/alpha", "b/zeta", "console/clear", "console/help"}
	if !reflect.DeepEqual(names, want) {
		t.Fatalf("got %q, want %q", names, want)
	}
}

func TestHelpOutput(t *testing.T) {
	r := NewRegistry()
	var inv Invocation
	_ = r.Register(loadCommand(&inv))
	_ = r.Register(Command{Name: "quit", Summary: "leave", Run: func(*Ctx, Invocation) error { return nil }})

	var out bytes.Buffer
	ctx := &Ctx{Out: &out}
	if err := r.Dispatch(ctx, "help"); err != nil {
		t.Fatal(err)
	}
	// Ungrouped commands sort first; names pad to the longest.
	want := "quit   leave\n" +
		"console:\n" +
		"clear  clear the log\n" +
		"help   list commands, or describe one\n" +
		"file:\n" +
		"load   load a document\n"
	if out.String() != want {
		t.Fatalf("help:\n%s\nwant:\n%s", out.String(), want)
	}

	out.Reset()
	if err := r.Dispatch(ctx, "help LD"); err != nil {
		t.Fatal(err)
	}
	want = "load NAME\naliases: ld\nLoads a named file.\n"
	if out.String() != want {
		t.Fatalf("help load:\n%q\nwant:\n%q", out.String(), want)
	}

	if err := r.Dispatch(ctx, "help nope"); err == nil || !strings.Contains(err.Error(), "unknown command") {
		t.Fatalf("help nope: %v", err)
	}
	// A nil Out must not panic.
	if err := r.Dispatch(&Ctx{}, "help"); err != nil {
		t.Fatal(err)
	}
}

func TestClearCallsHook(t *testing.T) {
	r := NewRegistry()
	if err := r.Dispatch(&Ctx{}, "clear"); err != nil {
		t.Fatal(err)
	}
	n := 0
	r.OnClear = func() { n++ }
	if err := r.Dispatch(&Ctx{}, "clear"); err != nil || n != 1 {
		t.Fatalf("n=%d err=%v", n, err)
	}
}

func TestCtxGo(t *testing.T) {
	var buf bytes.Buffer
	ctx := &Ctx{Out: &buf}
	done := make(chan struct{})
	ctx.Go(func(out io.Writer) {
		out.Write([]byte("hi"))
		close(done)
	})
	<-done
	if buf.String() != "hi" {
		t.Fatalf("got %q", buf.String())
	}

	hooked := false
	ctx = &Ctx{goFn: func(fn func(w io.Writer)) { hooked = true; fn(io.Discard) }}
	ctx.Go(func(io.Writer) {})
	if !hooked {
		t.Fatal("goFn not used")
	}
}

func TestRegisterRejectsNilRun(t *testing.T) {
	r := NewRegistry()
	err := r.Register(Command{Name: "norun"})
	if err == nil || !strings.Contains(err.Error(), `"norun"`) {
		t.Fatalf("Register(nil Run) = %v, want error naming the command", err)
	}
	if _, ok := r.Lookup("norun"); ok {
		t.Error("rejected command was registered")
	}
}

func TestUnknownCommandMessageIsShared(t *testing.T) {
	r := NewRegistry()
	d := r.Dispatch(&Ctx{}, "nope")
	h := r.Dispatch(&Ctx{}, "help nope")
	if d == nil || h == nil || d.Error() != h.Error() {
		t.Fatalf("dispatch %v, help %v: want identical errors", d, h)
	}
}

// A free-text command gets what was typed: an apostrophe is not a quote.
func TestDispatchRawArgs(t *testing.T) {
	r := NewRegistry()
	var got Invocation
	run := func(_ *Ctx, inv Invocation) error { got = inv; return nil }
	_ = r.Register(Command{Name: "say", RawArgs: true, Run: run})
	if err := r.Dispatch(&Ctx{}, `say don't  "panic" \o/`); err != nil {
		t.Fatal(err)
	}
	want := Invocation{Name: "say", Raw: `say don't  "panic" \o/`, ArgLine: `don't  "panic" \o/`, Args: []string{"don't", `"panic"`, `\o/`}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}
