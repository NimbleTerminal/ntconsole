// Copyright (c) 2026 Neomantra Corp.

package remote

import (
	"errors"
	"fmt"
	"strings"

	"nimbleterminal.dev/ntconsole"
	"nimbleterminal.dev/ntconsole/internal/cells"
)

// Rule says why another program may not run a command with args, or "" if it may.
// args are the words as the command gets them in [ntconsole.Invocation.Args]. So
// for a command with RawArgs the line breaks and blanks between them are gone: a
// rule that depends on those should refuse.
type Rule func(args []string) string

// Allow is the [Rule] of a command that another program may always run.
func Allow([]string) string { return "" }

// RefuseWith is a [Rule] that always refuses, and says why.
func RefuseWith(why string) Rule {
	if strings.TrimSpace(why) == "" { // which would let the command pass
		why = "it is not allowed remotely"
	}
	return func([]string) string { return why }
}

// Gate decides which lines of another program a console may run. Its zero value
// takes prompts and no command.
type Gate struct {
	// Rules are by the commands' names, not their aliases. A command without one is
	// refused.
	Rules map[string]Rule
	// Unknown is the rule for a command that the console doesn't have; nil refuses
	// it. If it allows one the line passes, and the console logs that it doesn't
	// know the command. But if Rules has a rule for that name, in lower case, that
	// is asked first. So a command that only some builds of a program have can be
	// refused for the same reason in all of them. Neither is given any arguments.
	Unknown Rule
	// Limit, when set, is called for each line that would pass, and only for those.
	// Its error refuses the line: too many have come, say.
	Limit func() error
}

// Check returns an error if another program may not have con run line, which says
// why in words for that program. A line with a slash is a command, which passes if
// its [Rule] takes it. Any other that is not blank is a prompt, and passes. No line
// passes if con is not in slash mode, as the two could not be told apart.
//
// The [ntconsole.Invocation] is the command that con would run, as
// [ntconsole.Registry.Parse] has it. It comes with an error too, as far as it is
// known. For a prompt it is zero.
//
// Check runs nothing. Call it on the goroutine that owns con, right before
// [ntconsole.Model.Run], as what a rule goes by may change. A line that has to wait
// is looked at when it comes with a Gate that has no Limit, and checked with the
// one that has when it is about to run.
func (g *Gate) Check(con *ntconsole.Model, line string) (ntconsole.Invocation, error) {
	var inv ntconsole.Invocation
	switch {
	case g == nil:
		return inv, errors.New("no line is taken remotely: there is no gate")
	case con == nil:
		return inv, errors.New("no line is taken remotely: there is no console")
	case !con.Slash():
		return inv, errors.New("no line is taken remotely: the console is not in slash mode")
	}
	what := "the prompt"
	if command, ok := strings.CutPrefix(line, "/"); ok {
		var err error
		if inv, err = g.command(con.Registry, command); err != nil {
			return inv, err
		}
		what = "/" + quoted(inv.Name)
	} else if strings.TrimSpace(line) == "" {
		return inv, errors.New("an empty line does nothing")
	}
	if g.Limit != nil {
		if err := g.Limit(); err != nil {
			return inv, fmt.Errorf("%s is not taken remotely: %w", what, err)
		}
	}
	return inv, nil
}

// command returns the command in line, which has no slash, and an error if its rule
// doesn't take it. The registry says which command and arguments those are.
func (g *Gate) command(registry *ntconsole.Registry, line string) (ntconsole.Invocation, error) {
	c, inv, err := registry.Parse(line)
	if c == nil {
		if err == nil {
			return inv, errors.New(`"/" names no command`)
		}
		return inv, g.unknown(inv.Name, err)
	}
	rule := g.Rules[c.Name]
	if rule == nil {
		return inv, refusal(c.Name, "it is not classified for remote use")
	}
	if err != nil {
		return inv, refusal(c.Name, err.Error())
	}
	if why := rule(inv.Args); why != "" {
		return inv, refusal(c.Name, why)
	}
	// Only now: why it is unavailable is for those who may run it.
	if c.Disabled != nil {
		if reason := c.Disabled(); reason != "" {
			return inv, refusal(c.Name, "it is unavailable: "+reason)
		}
	}
	return inv, nil
}

// unknown returns an error if a command that the console doesn't have is refused.
// err is what the console says of it.
func (g *Gate) unknown(name string, err error) error {
	if g.Unknown == nil {
		// Without its hint: help without a slash is a prompt here.
		return errors.New("the line is not taken remotely: " + quoted(strings.TrimSuffix(err.Error(), " — try help")))
	}
	for _, rule := range []Rule{g.Rules[name], g.Unknown} {
		if rule == nil {
			continue
		}
		if why := rule(nil); why != "" {
			return refusal(name, why)
		}
	}
	return nil
}

func refusal(name, why string) error {
	return fmt.Errorf("/%s is not taken remotely: %s", quoted(name), why)
}

const maxQuoted = 200 // characters that an error has of a line

// quoted is s, which may be the other program's, for an error: one line of plain
// text that is not too long.
func quoted(s string) string {
	s = cells.CleanForeign(s)
	n := 0
	for i := range s {
		if n == maxQuoted {
			return s[:i] + "…"
		}
		n++
	}
	return s
}
