// Copyright (c) 2026 Neomantra Corp.

package main

import (
	"context"
	"fmt"
	"io"
	"time"

	"nimbleterminal.dev/ntconsole"
)

// newConsole returns the console and its commands. Commands run inside
// Model.Update, on the goroutine that owns the game, so they may change it.
func (a *app) newConsole(store ntconsole.Store) *ntconsole.Model {
	con, _ := ntconsole.New(ntconsole.Options{ // an error here is only the history's, and is in the log
		Prompt:     "> ",
		Slash:      true, // "/speed 9" is a command, anything else is text
		Store:      store,
		HistoryMax: 200,
	})
	con.OnText = func(_ *ntconsole.Ctx, text string) { a.sign = text }
	for _, c := range a.commands() {
		if err := con.Registry.Register(c); err != nil {
			panic(err) // two commands with one name
		}
	}
	con.Log.Add(ntconsole.KindInfo, "Type / for the commands, or any text to put up a sign. Shift+tab or a click moves the keys to the game and back.")
	return con
}

func (a *app) commands() []ntconsole.Command {
	return []ntconsole.Command{
		{
			Name: "speed", Usage: "speed [STEPS]", Summary: "steps a second, 1 to 30", Group: "game",
			// Examples show what the argument looks like. Enter runs the line
			// as typed rather than picking one.
			Complete: func(args []string, _ string) []ntconsole.Candidate {
				if len(args) > 0 {
					return nil
				}
				return []ntconsole.Candidate{
					{Text: "4", Note: "slow", Example: true},
					{Text: "8", Note: "as it starts", Example: true},
					{Text: "20", Note: "fast", Example: true},
				}
			},
			Run: func(ctx *ntconsole.Ctx, inv ntconsole.Invocation) error {
				if len(inv.Args) > 0 {
					n, err := inv.Int(0)
					if err != nil {
						return err
					}
					if n < 1 || n > 30 {
						return fmt.Errorf("speed is 1 to 30")
					}
					a.game.speed = n
				}
				fmt.Fprintln(ctx.Out, "speed", a.game.speed)
				return nil
			},
		},
		{
			Name: "level", Usage: "level [NAME]", Summary: "start a level", Group: "game",
			// "Two Rooms" is given plainly. The console quotes it when it is
			// inserted, so that it stays one argument.
			Complete: func(args []string, _ string) (cands []ntconsole.Candidate) {
				if len(args) > 0 {
					return nil
				}
				for _, l := range levels {
					cands = append(cands, ntconsole.Candidate{Text: l.name, Note: l.note})
				}
				return cands
			},
			Run: func(ctx *ntconsole.Ctx, inv ntconsole.Invocation) error {
				if len(inv.Args) > 0 && !a.game.load(inv.Arg(0)) {
					return fmt.Errorf("no level %q", inv.Arg(0))
				}
				fmt.Fprintln(ctx.Out, "level", a.game.level)
				return nil
			},
		},
		{
			Name: "autopilot", Aliases: []string{"auto"}, Usage: "autopilot [on|off]", Summary: "let the snake steer itself", Group: "game",
			Complete: func(args []string, _ string) []ntconsole.Candidate {
				if len(args) > 0 {
					return nil
				}
				return []ntconsole.Candidate{{Text: "on"}, {Text: "off"}}
			},
			Run: func(ctx *ntconsole.Ctx, inv ntconsole.Invocation) error {
				switch inv.Arg(0) {
				case "":
				case "on", "off":
					a.game.autopilot = inv.Arg(0) == "on"
				default:
					return fmt.Errorf("autopilot is on or off, not %q", inv.Arg(0))
				}
				fmt.Fprintln(ctx.Out, "autopilot", onOff(a.game.autopilot))
				return nil
			},
		},
		{
			Name: "restart", Usage: "restart", Summary: "start the level again", Group: "game",
			Run: func(*ntconsole.Ctx, ntconsole.Invocation) error {
				a.game.restart()
				return nil
			},
		},
		{
			Name: "pause", Usage: "pause", Summary: "hold the game", Group: "game",
			Run: func(*ntconsole.Ctx, ntconsole.Invocation) error {
				a.pause()
				return nil
			},
		},
		{
			Name: "resume", Usage: "resume [SECONDS]", Summary: "go on, after a countdown if you give one", Group: "game",
			Disabled: func() string {
				if !a.game.paused {
					return "the game is not paused"
				}
				return ""
			},
			Run: func(ctx *ntconsole.Ctx, inv ntconsole.Invocation) error {
				n := 0
				if len(inv.Args) > 0 {
					var err error
					if n, err = inv.Int(0); err != nil {
						return err
					}
				}
				a.countDown(ctx, n)
				return nil
			},
		},
		{
			Name: "stats", Usage: "stats [copy]", Summary: "the score so far, or copy it", Group: "game",
			Complete: func(args []string, _ string) []ntconsole.Candidate {
				if len(args) > 0 {
					return nil
				}
				return []ntconsole.Candidate{{Text: "copy", Note: "to the clipboard"}}
			},
			Run: func(ctx *ntconsole.Ctx, inv ntconsole.Invocation) error {
				g := a.game
				s := fmt.Sprintf("score %d, best %d, length %d, level %s, speed %d", g.score, g.best, len(g.body), g.level, g.speed)
				fmt.Fprintln(ctx.Out, s)
				if inv.Arg(0) == "copy" {
					ctx.Copy(s) // the host writes the clipboard: see app.Update
				}
				return nil
			},
		},
	}
}

func (a *app) pause() {
	a.cancel() // a countdown still going
	a.game.paused = true
}

// countDown resumes the game n seconds from now. The counting runs on a
// goroutine, which may write to the log but not touch the game: it sends on
// a.resume, and the next tick does the rest.
func (a *app) countDown(ctx *ntconsole.Ctx, n int) {
	a.cancel()
	var going context.Context
	going, a.cancel = context.WithCancel(context.Background())
	second := a.second
	ctx.Go(func(out io.Writer) {
		for ; n > 0; n-- {
			fmt.Fprintf(out, "%d… ", n) // shows at once, though the line has not ended
			select {
			case <-going.Done():
				fmt.Fprintln(out, "cancelled")
				return
			case <-time.After(second):
			}
		}
		fmt.Fprintln(out, "go")
		a.resume <- going
	})
}

func onOff(b bool) string {
	if b {
		return "on"
	}
	return "off"
}
