---
title: "Getting started"
weight: 10
---

# Getting started

`ntconsole` is the part of a console that is the same everywhere: the prompt, the commands, the log. Your program owns the screen and the input. Three rules explain most of the API:

- **You pass keys in and draw lines out.** `Model.Update` takes a key and says whether the console used it. `Model.Screen` returns what to draw. Nothing is printed behind your back.
- **One goroutine owns the console.** Call it from the goroutine that handles your input. Only the log and its writers may be used from others.
- **Commands are functions.** They run inside `Update`, on that same goroutine, so they can change your program's state directly.

## Install

`ntconsole` is a Go module and needs Go 1.26 or later. It builds with `CGO_ENABLED=0`.

```sh
go get nimbleterminal.dev/ntconsole@latest
```

## A complete program

This is a whole [Bubble Tea](https://github.com/charmbracelet/bubbletea) program with one command.

```go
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
```

It is [`examples/hello`](https://github.com/NimbleTerminal/ntconsole/tree/main/examples/hello) in the repository: run it with `go -C examples run ./hello`. Type `/greet world`, then some text without a slash:

```
> /greet world
hello, world
> just text
you said: just text
```

Type `/` alone to see the [command menu]({{< relref "menu" >}}). `/help` and `/clear` are built in.

## What each part does

| In the program | Why |
| --- | --- |
| `Options.Slash` | A line that starts with `/` is a command and anything else goes to `OnText`. Without it every line is a command, typed without the slash. |
| `con.Log.Add` | Puts the program's own text in the log, here an introduction. |
| `con.SetSize` | Tells the console how big it is drawn, so that it scrolls by the rows you see. |
| `con.Update` returning false | The console has no use for that key, so it is yours. Ctrl+C on an empty line is one. |
| `teaconsole.Wait` and `ChangedMsg` | Wakes the program when a goroutine writes to the log. Return `Wait` again after each `ChangedMsg`. |
| `teaconsole.Copy` | Puts a mouse selection on the clipboard. |

## The packages

| Package | Imports | Use it for |
| --- | --- | --- |
| `ntconsole` | the standard library and `charmbracelet/x/ansi` | The console itself, and drawing it as terminal text |
| `ntconsole/teaconsole` | Bubble Tea v2 | Turning Bubble Tea's keys, pastes and mouse events into the console's |
| `ntconsole/tinyconsole` | TinyBubbles | Drawing the console onto an image, in a pixel font |
| `ntconsole/remote` | the standard library | Letting another process type into the console |

A Go program links only the packages it imports, so one that draws an image does not carry Bubble Tea.

Next: [give it more commands]({{< relref "commands" >}}), or see how to [put it in a game]({{< relref "hosting" >}}).
