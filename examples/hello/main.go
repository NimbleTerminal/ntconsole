// Copyright (c) 2026 Neomantra Corp.

// Command hello is the smallest complete ntconsole program: a console that
// fills the terminal, with one command, /greet.
//
// It shows what every host of a console does, here with Bubble Tea: pass it
// keys, pastes and mouse events, tell it its size, draw it, wake when its log
// changes, and copy what is selected. The README and the guide's Getting
// started page show this file from the next line on, and a test compares them.
// For a console that shares the screen with a game, see ../snake.
package main

import (
	"fmt"
	"os"

	tea "charm.land/bubbletea/v2"

	"nimbleterminal.dev/ntconsole"
	"nimbleterminal.dev/ntconsole/teaconsole"
)

const intro = `hello: the smallest complete ntconsole program

ntconsole is an in-game console for Go: this prompt, its commands and this log.
A game shows it over or next to its own screen. Here it is the whole program.

Try:
  /greet world   the one command this program adds
  /              the menu of commands
  any text       without a slash, it goes to the program, which repeats it
  up, ctrl+r     lines you entered before
  a mouse drag   selects text here, and copies it

/help lists the commands. Ctrl+C on an empty line quits.
`

type app struct {
	con  *ntconsole.Model
	w, h int
}

func (a *app) Init() tea.Cmd { return teaconsole.Wait(a.con.Log) }

func (a *app) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		a.w, a.h = msg.Width, msg.Height
		a.con.SetSize(a.w, a.h, nil)
	case teaconsole.ChangedMsg: // something wrote to the log
		return a, teaconsole.Wait(a.con.Log)
	case tea.PasteMsg:
		a.con.Update(teaconsole.PasteFrom(msg))
	case tea.KeyPressMsg:
		if !a.con.Update(teaconsole.KeyFrom(msg)) && msg.String() == "ctrl+c" {
			return a, tea.Quit
		}
	case tea.MouseMsg:
		if ev, ok := teaconsole.MouseFrom(msg, 0, 0); ok {
			a.con.Mouse(ev, a.con.Screen(), a.w, a.h, nil)
		}
	}
	cmd, _ := teaconsole.Copy(a.con) // a selection, or a command, asked to copy
	return a, cmd
}

func (a *app) View() tea.View {
	v := tea.NewView(ntconsole.RenderTerm(a.con.Screen(), a.w, a.h, ntconsole.DefaultTermTheme()))
	v.AltScreen = true
	v.MouseMode = tea.MouseModeCellMotion
	return v
}

func main() {
	con, _ := ntconsole.New(ntconsole.Options{Prompt: "> ", Slash: true})
	con.Registry.Register(ntconsole.Command{
		Name:    "greet",
		Usage:   "greet NAME",
		Summary: "say hello",
		Run: func(ctx *ntconsole.Ctx, inv ntconsole.Invocation) error {
			fmt.Fprintf(ctx.Out, "hello, %s\n", inv.Arg(0))
			return nil
		},
	})
	con.OnText = func(ctx *ntconsole.Ctx, text string) {
		fmt.Fprintln(ctx.Out, "you said:", text)
	}
	con.Log.Add(ntconsole.KindOutput, intro)
	if _, err := tea.NewProgram(&app{con: con}).Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
