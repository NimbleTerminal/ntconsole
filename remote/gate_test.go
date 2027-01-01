// Copyright (c) 2026 Neomantra Corp.

package remote

import (
	"errors"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
	"unicode"

	"nimbleterminal.dev/ntconsole"
)

// gated is a console with commands, and a gate for it. It records what the gate
// asked the rules about, and what the console ran.
type gated struct {
	con        *ntconsole.Model
	gate       *Gate
	asked, ran []ntconsole.Invocation // of which only Name and Args are set
	prompts    int
	counted    int // by the gate's Limit
}

func newGated(t *testing.T, slash bool) *gated {
	t.Helper()
	con, err := ntconsole.New(ntconsole.Options{Slash: slash})
	if err != nil {
		t.Fatal(err)
	}
	g := &gated{con: con, gate: &Gate{Rules: map[string]Rule{}}}
	con.OnText = func(*ntconsole.Ctx, string) { g.prompts++ }
	run := func(_ *ntconsole.Ctx, inv ntconsole.Invocation) error {
		g.ran = append(g.ran, ntconsole.Invocation{Name: inv.Name, Args: inv.Args})
		return nil
	}
	for _, c := range []ntconsole.Command{
		{Name: "speed", Aliases: []string{"sp"}},
		{Name: "say", RawArgs: true},
		{Name: "stop"},
		{Name: "trust"},
		{Name: "agent"},
		{Name: "Go", Aliases: []string{"é"}},
		{Name: "off", Disabled: func() string { return "not now" }},
		{Name: "bare"},
		{Name: "locked", Disabled: func() string { return "the vault is shut" }},
		{Name: "hidden", Disabled: func() string { return "the vault is shut" }},
	} {
		c.Run = run
		if err := con.Registry.Register(c); err != nil {
			t.Fatal(err)
		}
	}
	return g
}

// rule records what it is asked about a command, and says why.
func (g *gated) rule(name, why string) Rule {
	return func(args []string) string {
		g.asked = append(g.asked, ntconsole.Invocation{Name: name, Args: slices.Clone(args)})
		return why
	}
}

func TestGate(t *testing.T) {
	g := newGated(t, true)
	for _, name := range []string{"speed", "say", "stop", "off", "gone"} {
		g.gate.Rules[name] = g.rule(name, "")
	}
	g.gate.Rules["trust"] = RefuseWith("set at the keyboard")
	g.gate.Rules["bare"] = nil
	g.gate.Rules["locked"] = RefuseWith("set at the keyboard")
	long := strings.Repeat("n", 10_000)
	const unknown = "the line is not taken remotely: unknown command "

	for _, tc := range []struct {
		line string
		name string   // of the command, also if it is refused
		args []string // that it has
		rule bool     // whether the command's rule was asked
		err  string
	}{
		{line: "/speed 5", name: "speed", args: []string{"5"}, rule: true},
		{line: "/SP 5", name: "speed", args: []string{"5"}, rule: true},
		{line: "/\u00a0speed\t5\u0085", name: "speed", args: []string{"5"}, rule: true}, // trimmed as the console does
		{line: `/say it's "me"`, name: "say", args: []string{"it's", `"me"`}, rule: true},
		{line: "/stop", name: "stop", rule: true},
		{line: "hello there"},
		{line: " /trust edits"}, // which the console takes for a prompt too
		{line: "", err: "an empty line does nothing"},
		{line: " \t\n\u00a0", err: "an empty line does nothing"},
		{line: "/agent", name: "agent", err: "/agent is not taken remotely: it is not classified for remote use"},
		{line: "/bare", name: "bare", err: "/bare is not taken remotely: it is not classified for remote use"},
		// Without the console's hint: help without a slash is a prompt here.
		{line: "/nope", name: "nope", err: unknown + `"nope"`},
		{line: "/Gone 5", name: "gone", err: unknown + `"Gone"`},
		{line: "//speed", name: "/speed", err: unknown + `"/speed"`},
		{line: "/", err: `"/" names no command`},
		{line: "/  ", err: `"/" names no command`},
		{line: `/speed "5`, name: "speed", err: `/speed is not taken remotely: unterminated " quote`},
		{line: "/off", name: "off", rule: true, err: "/off is not taken remotely: it is unavailable: not now"},
		{line: `/off "`, name: "off", err: `/off is not taken remotely: unterminated " quote`},
		// Why a command is unavailable is only for who may run it.
		{line: "/locked", name: "locked", err: "/locked is not taken remotely: set at the keyboard"},
		{line: "/hidden", name: "hidden", err: "/hidden is not taken remotely: it is not classified for remote use"},
		{line: "/trust edits", name: "trust", args: []string{"edits"}, err: "/trust is not taken remotely: set at the keyboard"},
		{line: "/x\x1b[2J\u202e", name: "x\x1b[2j\u202e", err: unknown + `"x\x1b[2J\u202e"`},
		{line: "/" + long, name: long, err: unknown + `"` + strings.Repeat("n", maxQuoted-len(`unknown command "`)) + `…`},
	} {
		g.asked = nil
		inv, err := g.gate.Check(g.con, tc.line)
		got := ""
		if err != nil {
			got = err.Error()
		}
		if got != tc.err {
			t.Errorf("%.40q: the error is %q, want %q", tc.line, got, tc.err)
		}
		want := ntconsole.Invocation{Name: tc.name, Args: tc.args}
		if !same(inv, want) {
			t.Errorf("%.40q: the command is %.40q with %q, want %.40q with %q", tc.line, inv.Name, inv.Args, want.Name, want.Args)
		}
		if asked := len(g.asked) == 1 && same(g.asked[0], want); asked != tc.rule || !asked && len(g.asked) > 0 {
			t.Errorf("%.40q: the rules were asked %+v, want %+v: %v", tc.line, g.asked, want, tc.rule)
		}
	}
	if len(g.ran) > 0 || g.prompts > 0 || len(g.con.Log.Entries()) > 0 {
		t.Errorf("Check ran something: %+v, %d prompts, %+v", g.ran, g.prompts, g.con.Log.Entries())
	}
}

func same(a, b ntconsole.Invocation) bool { return a.Name == b.Name && slices.Equal(a.Args, b.Args) }

// A program can leave a command that the console doesn't have to the console,
// which says so, and still refuse those that another build of it has.
func TestGateUnknownCommand(t *testing.T) {
	g := newGated(t, true)
	g.gate.Unknown = Allow
	g.gate.Rules["agent"] = RefuseWith("only at the keyboard") // which the console has
	g.gate.Rules["allow"] = RefuseWith("only at the keyboard") // and has not
	g.gate.Rules["ride"] = g.rule("ride", "")
	limited := 0
	g.gate.Limit = func() error { limited++; return nil }
	for _, tc := range []struct{ line, name, err string }{
		{line: "/nope 5", name: "nope"},
		{line: "/Ride 5", name: "ride"},
		{line: "/ALLOW place", name: "allow", err: "/allow is not taken remotely: only at the keyboard"},
		{line: "/agent", name: "agent", err: "/agent is not taken remotely: only at the keyboard"},
		{line: "/bare", name: "bare", err: "/bare is not taken remotely: it is not classified for remote use"},
		{line: "/", err: `"/" names no command`},
	} {
		limited = 0
		inv, err := g.gate.Check(g.con, tc.line)
		got := ""
		if err != nil {
			got = err.Error()
		}
		if got != tc.err || inv.Name != tc.name {
			t.Errorf("%q: %q, %q, want %q, %q", tc.line, inv.Name, got, tc.name, tc.err)
		}
		if passes := err == nil; passes != (limited == 1) {
			t.Errorf("%q: passes: %v, and the limit was asked %d times", tc.line, passes, limited)
		}
	}
	if len(g.asked) != 1 || g.asked[0].Args != nil {
		t.Errorf("the rule of a command that the console lacks was asked %+v, want once, without arguments", g.asked)
	}
	g.con.Run("/nope 5")
	entries := g.con.Log.Entries()
	if last := entries[len(entries)-1]; last.Kind != ntconsole.KindError || last.Text != `unknown command "nope" — try /help` {
		t.Errorf("the console says %+v", last)
	}
	g.gate.Unknown = RefuseWith("nothing of the sort")
	if _, err := g.gate.Check(g.con, "/nope"); err == nil || err.Error() != "/nope is not taken remotely: nothing of the sort" {
		t.Errorf("a rule that refuses what is unknown: %v", err)
	}
	// The name is whatever the other program sent.
	_, err := g.gate.Check(g.con, "/"+strings.Repeat("n", 10_000)+"\x1b[2J")
	if err == nil || len(err.Error()) > 2*maxQuoted || strings.ContainsRune(err.Error(), '\x1b') {
		t.Errorf("a long name: %.300q", err)
	}
}

func TestGateTakesNoLineItCannotJudge(t *testing.T) {
	g := newGated(t, false) // not in slash mode
	g.gate.Rules["speed"] = Allow
	g.gate.Unknown = Allow
	for _, line := range []string{"/speed 5", "speed 5", "hello there"} {
		_, err := g.gate.Check(g.con, line)
		if err == nil || !strings.Contains(err.Error(), "not in slash mode") {
			t.Errorf("%q: %v", line, err)
		}
	}
	slash := newGated(t, true)
	var none *Gate
	for _, line := range []string{"/speed 5", "hello there"} {
		if _, err := none.Check(slash.con, line); err == nil {
			t.Errorf("%q: passes without a gate", line)
		}
		if _, err := slash.gate.Check(nil, line); err == nil {
			t.Errorf("%q: passes without a console", line)
		}
	}
}

// Limit is asked for the lines that would pass, and no others.
func TestGateLimit(t *testing.T) {
	g := newGated(t, true)
	g.gate.Rules["speed"] = Allow
	g.gate.Rules["trust"] = RefuseWith("set at the keyboard")
	full := errors.New("two lines a minute; try again in a moment")
	taken := 0
	g.gate.Limit = func() error {
		if taken == 2 {
			return full
		}
		taken++
		return nil
	}
	for _, line := range []string{"/trust", "/nope", `/speed "`, "/off", "/", ""} {
		if _, err := g.gate.Check(g.con, line); err == nil {
			t.Fatalf("%q passes", line)
		}
	}
	if taken != 0 {
		t.Fatalf("refused lines took %d", taken)
	}
	for _, line := range []string{"/speed 1", "hello"} {
		if _, err := g.gate.Check(g.con, line); err != nil {
			t.Fatalf("%q: %v", line, err)
		}
	}
	for line, what := range map[string]string{"/speed 3": "/speed is", "hello": "the prompt is"} {
		_, err := g.gate.Check(g.con, line)
		if want := what + " not taken remotely: " + full.Error(); !errors.Is(err, full) || err.Error() != want {
			t.Errorf("%q: %v, want %q", line, err, want)
		}
	}
	// A line that is refused for what it is says so, full or not.
	if _, err := g.gate.Check(g.con, "/trust"); err == nil || !strings.Contains(err.Error(), "set at the keyboard") {
		t.Errorf("/trust: %v", err)
	}
	// A line that has to wait is looked at by a gate without the limit.
	look := *g.gate
	look.Limit = nil
	if _, err := look.Check(g.con, "/speed 4"); err != nil {
		t.Errorf("a look at a line when the limit is reached: %v", err)
	}
}

// A rule that refuses does so also if it was not told why.
func TestRefuseWithoutAReason(t *testing.T) {
	g := newGated(t, true)
	for _, why := range []string{"", " \t\n"} {
		g.gate.Rules["speed"] = RefuseWith(why)
		const want = "/speed is not taken remotely: it is not allowed remotely"
		if _, err := g.gate.Check(g.con, "/speed 5"); err == nil || err.Error() != want {
			t.Errorf("RefuseWith(%q): %v, want %q", why, err, want)
		}
	}
}

// What the gate judges is what the console then runs, however the line is spelled.
func TestGateJudgesWhatTheConsoleRuns(t *testing.T) {
	g := newJudged(t)
	names := []string{"speed", "SPEED", "sp", "Sp", "ſp", "say", "sAy", "stop", "trust", "agent", "go", "É", "off", "bare", "help", "nope"}
	blank := []string{" ", " ", " ", "\t", "\r", "\n", "\r\n", "\v", "\f", "\u00a0", "\u0085", "\u2003", "\u2028", "\u200b"}
	other := []string{`"`, `'`, `\`, "/", "//", "x", "5", "it's", "é", "\x00", "\xff", "\ufeff"}
	all := slices.Concat(names, blank, other)
	rnd := rand.New(rand.NewPCG(1, 2))
	pick := func(of []string) string { return of[rnd.IntN(len(of))] }
	const lines = 20_000
	passed := 0
	for range lines {
		var b strings.Builder
		if rnd.IntN(10) > 0 {
			b.WriteString("/")
		}
		for rnd.IntN(8) == 0 {
			b.WriteString(pick(slices.Concat(blank, []string{"/"})))
		}
		if rnd.IntN(10) > 0 {
			b.WriteString(pick(names))
			if rnd.IntN(8) > 0 {
				b.WriteString(pick(blank))
			}
		}
		for range rnd.IntN(8) {
			b.WriteString(pick(all))
		}
		if g.runs(t, b.String()) {
			passed++
		}
	}
	if passed < lines/5 || passed > lines*4/5 {
		t.Errorf("%d of %d passed: the lines do not try both", passed, lines)
	}
}

// newJudged is a console whose gate has rules that are recorded, for runs.
func newJudged(t *testing.T) *gated {
	g := newGated(t, true)
	for _, name := range []string{"speed", "say", "Go", "off"} {
		g.gate.Rules[name] = g.rule(name, "")
	}
	stop := g.rule("stop", "")
	g.gate.Rules["stop"] = func(args []string) string {
		stop(args)
		if len(args) > 0 {
			return "not with arguments"
		}
		return ""
	}
	g.gate.Limit = func() error { g.counted++; return nil }
	return g
}

// runs reports whether line passes. It checks that the gate runs nothing, and that
// the console runs the command and arguments that a rule was asked about, and
// that Check returned.
func (g *gated) runs(t *testing.T, line string) bool {
	t.Helper()
	g.asked, g.ran, g.prompts, g.counted = nil, nil, 0, 0
	g.con.Log.Clear()
	judged, err := g.gate.Check(g.con, line)
	if len(g.ran) > 0 || g.prompts > 0 || len(g.con.Log.Entries()) > 0 {
		t.Fatalf("%q: Check ran something", line)
	}
	if passes := err == nil; passes != (g.counted == 1) {
		t.Fatalf("%q: passes: %v, and the limit counted %d", line, passes, g.counted)
	}
	if err != nil {
		if s := err.Error(); len(s) > 8*maxQuoted || strings.ContainsFunc(s, unicode.IsControl) {
			t.Fatalf("%q: the error is %q", line, s)
		}
		return false
	}
	asked := g.asked
	g.con.Run(line)
	if !strings.HasPrefix(line, "/") {
		if judged.Name != "" || len(asked) > 0 || len(g.ran) > 0 || g.prompts != 1 {
			t.Fatalf("%q passed as a prompt: rules %+v, ran %+v, %d prompts", line, asked, g.ran, g.prompts)
		}
		return true
	}
	// The built-in commands have no rule here, so what passes is one of the recorded.
	if len(asked) != 1 || len(g.ran) != 1 || !same(asked[0], g.ran[0]) || !same(judged, g.ran[0]) || g.prompts != 0 {
		t.Fatalf("%q: the rules were asked %q, Check returned %q, and the console ran %q", line, asked, judged, g.ran)
	}
	return true
}
