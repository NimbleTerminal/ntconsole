---
title: "ntconsole"
type: docs
bookToC: false
---

# ntconsole

An in-game console for Go: the line you drop down over a game to type commands, read what happened and change things as they run. It has a prompt with history and completion, a command menu, scrollback you can select from, and renderers for a terminal or an image.

<img class="poster" src="images/menu.png" alt="A console above a snake game, with its command menu open">

[**Try it in your browser →**](https://nimbleterminal.github.io/ntconsole/) It is a Go terminal program compiled to WebAssembly.

## A first look

```go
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
```

[Getting started](guide/getting-started/) turns that into a complete program.

## What it does

- **A prompt** with emacs-style editing, a kill ring, history that survives restarts, and reverse search.
- **Commands** with aliases, quoted arguments, help, and completion that works as you type.
- **A log** that any goroutine can write to, scrolls by the rows on screen, and shows a line while it is still being written.
- **Mouse selection and copying**, by drag, word or line.
- **Your screen, not its own.** The console never touches the terminal. You give it keys and it gives you lines to draw, so it fits a Bubble Tea program, a browser page or a rendered frame.
- **Remote control**: another process can send it lines and follow its log.

## Where to look

- **[Guide](guide/)**: from a first program through commands, output, input and drawing.
- **[Snake](guide/snake/)**: the example game, and where to find each technique in it.
- **[API reference](https://pkg.go.dev/nimbleterminal.dev/ntconsole)** on pkg.go.dev.

## Source

ntconsole is MIT-licensed, copyright Neomantra Corp. The source and issues are on [GitHub](https://github.com/NimbleTerminal/ntconsole).
