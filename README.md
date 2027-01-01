# ntconsole — an in-game console for Go

<p>
    <a href="https://github.com/NimbleTerminal/ntconsole/tags"><img src="https://img.shields.io/github/tag/NimbleTerminal/ntconsole.svg" alt="Latest Release"></a>
    <a href="https://github.com/NimbleTerminal/ntconsole/actions/workflows/ci.yml"><img src="https://github.com/NimbleTerminal/ntconsole/actions/workflows/ci.yml/badge.svg?branch=main" alt="CI"></a>
    <a href="https://pkg.go.dev/nimbleterminal.dev/ntconsole"><img src="https://pkg.go.dev/badge/nimbleterminal.dev/ntconsole.svg" alt="Go Reference"></a>
    <a href="https://nimbleterminal.github.io/ntconsole/"><img src="https://img.shields.io/badge/demo-WebAssembly-4dd8f0.svg" alt="Live Demo"></a>
    <a href="./LICENSE"><img src="https://img.shields.io/badge/license-MIT-blue.svg" alt="License: MIT"></a>
</p>

`ntconsole` is the line you drop down over a game to type commands, read what happened and change things as they run. It gives you the prompt, the commands and the log. Your program keeps the screen and the input: you pass keys in and draw lines out. The same console works in a [Bubble Tea](https://github.com/charmbracelet/bubbletea) program, a browser page or a rendered frame.

[Try it in your browser](https://nimbleterminal.github.io/ntconsole/) · [Guide](https://nimbleterminal.github.io/ntconsole/docs/) · [Examples](./examples) · [API](https://pkg.go.dev/nimbleterminal.dev/ntconsole)

![A console above a snake game, with its command menu open](docs/images/menu.png)

- **Prompt**: emacs-style editing with a kill ring, history that survives restarts, reverse search.
- **Commands**: aliases, quoted arguments, help, and a menu that completes names and values as you type.
- **Questions**: a command or your program asks before it does something, or before it lets an AI agent do it, and one key answers.
- **Log**: written from any goroutine, scrolled by the rows on screen, and showing a line while it is still being written.
- **Mouse**: select by drag, word or line, and copy.
- **Drawing**: terminal text or an `image.RGBA`, with an optional frame, or a renderer of your own.
- **Remote control**: another process can enter lines and follow the log.

## Installation

`ntconsole` needs Go 1.27 or newer and builds with `CGO_ENABLED=0`.

```sh
go get nimbleterminal.dev/ntconsole@latest
```

## Quickstart

A complete program with one command. Type `/greet world`, or `/` for the menu.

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

[Getting started](https://nimbleterminal.github.io/ntconsole/docs/guide/getting-started/) explains each part, and [Putting it in a game](https://nimbleterminal.github.io/ntconsole/docs/guide/hosting/) covers opening, closing and sharing the keys. For a program with more to show than lines, such as the steps of a build, `blocks.New` makes the same console with [output that opens and closes](https://nimbleterminal.github.io/ntconsole/docs/guide/blocks/).

## Packages

| Package | Purpose | Builds for |
| --- | --- | --- |
| [`ntconsole`](https://pkg.go.dev/nimbleterminal.dev/ntconsole) | The console, and drawing it as terminal text. Imports only the standard library and `charmbracelet/x/ansi` | native, `js/wasm`, TinyGo |
| [`ntconsole/blocks`](./blocks) | The console with output made of blocks, which open and close | native, `js/wasm`, TinyGo |
| [`ntconsole/teaconsole`](./teaconsole) | Turns Bubble Tea v2 keys, pastes and mouse events into the console's, and copies to the clipboard | native, `js/wasm` |
| [`ntconsole/tinyconsole`](./tinyconsole) | Draws the console onto an image with TinyBubbles, in the Tiny5 Mono pixel font | native, `js/wasm`, TinyGo |
| [`ntconsole/remote`](./remote) | Lets another process on the machine enter lines and read the log, and says which lines it may run | native; the gate everywhere |

## Examples

The [examples](./examples) are a separate Go module, so the library does not inherit their dependencies.

| Example | Run | Shows |
| --- | --- | --- |
| [`hello`](./examples/hello) | `task run-hello` | The program above |
| [`jobs`](./examples/jobs) | `task run-jobs` | Output that opens and closes: the steps of a build, one of which fails |
| [`snake`](./examples/snake) | `task run-snake`, or [in the browser](https://nimbleterminal.github.io/ntconsole/) | A game with a console above it: commands that change it as it runs, completion, background output, copying and saved history |

Without [Task](https://taskfile.dev), use `go -C examples run ./snake`.

## Guide

| | In the guide |
| --- | --- |
| Arguments, completion, help | [Commands](https://nimbleterminal.github.io/ntconsole/docs/guide/commands/) · [The command menu](https://nimbleterminal.github.io/ntconsole/docs/guide/menu/) |
| Writing to the log, goroutines | [Output and background work](https://nimbleterminal.github.io/ntconsole/docs/guide/output/) |
| Output that opens and closes | [Output that opens and closes](https://nimbleterminal.github.io/ntconsole/docs/guide/blocks/) |
| Keys, size, mouse, clipboard | [Putting it in a game](https://nimbleterminal.github.io/ntconsole/docs/guide/hosting/) |
| Frames, colors, images, your own renderer | [Drawing](https://nimbleterminal.github.io/ntconsole/docs/guide/drawing/) |
| Keeping lines between runs | [History](https://nimbleterminal.github.io/ntconsole/docs/guide/history/) |
| Every key | [Keys and mouse](https://nimbleterminal.github.io/ntconsole/docs/guide/keys/) |
| Scripts, tests and agents | [Driving it from another process](https://nimbleterminal.github.io/ntconsole/docs/guide/remote/) |
| What it does not do | [Limits](https://nimbleterminal.github.io/ntconsole/docs/guide/limits/) |

The guide's source is in [`docs/hugo/content/guide`](./docs/hugo/content/guide).

## Open Collaboration

Run `task ci` before submitting changes. [AGENTS.md](./AGENTS.md) states the rules the code keeps to, and the guide's [Development](https://nimbleterminal.github.io/ntconsole/docs/guide/development/) page covers the examples, the browser demo and the guide.

- [Report an issue](https://github.com/NimbleTerminal/ntconsole/issues)
- [Submit a pull request](https://github.com/NimbleTerminal/ntconsole/pulls)

## License

[MIT License](./LICENSE) — Copyright (c) 2026 [Neomantra Corp](https://www.neomantra.com).

`tinyconsole` includes glyphs from [Tiny5 Mono](https://github.com/Gissio/font_Tiny5Mono) by Stefan Schmidt, under the [SIL Open Font License 1.1](./tinyconsole/fonts/OFL.txt). The guide uses the [hugo-book](https://github.com/alex-shpak/hugo-book) theme (MIT) and [Open Sans](https://fonts.google.com/specimen/Open+Sans) ([SIL Open Font License](./docs/hugo/static/fonts/OFL.txt)).

----
Made with :heart: and :fire: by the team behind [Nimble Terminal](https://nimbleterminal.dev).
