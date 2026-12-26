---
title: "Output and background work"
weight: 40
---

# Output and background work

Everything the console shows above the prompt is its log, `con.Log`: what was typed, what commands printed, their errors, and anything you add.

## From a command

Write to `ctx.Out`. It is an `io.Writer`, so `fmt.Fprintf` and anything else that takes a writer will do. `ctx.Err` is the same in the error color, though returning an error is usually simpler.

Text only: colors and other control sequences are removed, and a byte that is not UTF-8 becomes `�`, so output cannot disturb the screen. The [theme]({{< relref "drawing#colors" >}}) colors each kind of line.

| Kind | Is | Drawn |
| --- | --- | --- |
| `KindEcho` | a line you entered | grey |
| `KindOutput` | what a command wrote to `ctx.Out` | plain |
| `KindError` | an error a command returned, or wrote to `ctx.Err` | red |
| `KindInfo` | a notice from the program | faint |
| `KindRemote` | a line run by `con.Run` | faint, marked `⇢` |

## From the game

Add a line yourself when something happens:

```go
con.Log.Add(ntconsole.KindInfo, "a door opens somewhere")
```

The log is safe to use from any goroutine. It also makes a good home for the program's own logging, which has nowhere else to go while a game has the screen:

```go
logger := slog.New(slog.NewTextHandler(con.Log.Writer(ntconsole.KindInfo), nil))
```

The log keeps the newest 1,000 lines, or `Options.LogMax`.

## Background work

A command that takes a while should not hold up the game. `ctx.Go` runs a function on a goroutine and gives it a writer of its own:

```go
Run: func(ctx *ntconsole.Ctx, inv ntconsole.Invocation) error {
	regions := world.snapshot() // copied here, while it is safe to read the world
	ctx.Go(func(out io.Writer) {
		fmt.Fprint(out, "saving")
		for _, r := range regions {
			if err := save(r); err != nil {
				fmt.Fprintln(out, " failed:", err)
				return
			}
			fmt.Fprint(out, ".")
		}
		fmt.Fprintln(out, " done")
	})
	return nil
},
```

The line shows at once and grows a dot at a time: `saving`, `saving.`, `saving..`, `saving.. done`. A line needs its newline only when it is finished.

Two rules keep this safe:

- **Do not touch the game from the goroutine.** Read what it needs before `ctx.Go`, and send the result back to the goroutine that owns the game, over a channel or as a Bubble Tea message. The example's [`/resume`]({{< relref "snake#a-countdown-in-the-background" >}}) does this.
- **Use `out`, not `ctx.Out`,** which belongs to the command and is flushed when `Run` returns.

## Redrawing

Output from another goroutine arrives when nothing else is happening, so the program has to be woken to draw it. `con.Log.Changed()` is a channel that receives a value after each change. With Bubble Tea, `teaconsole.Wait` turns that into a message, as in [Getting started]({{< relref "getting-started" >}}). A game that redraws every frame can ignore it. `con.Log.Wake()` sends the same signal, for something of your own that is drawn beside the log.

## Reading the log

`con.Log.Entries()` returns the lines held, for a command that saves or copies them. `con.Log.Pending()` returns the ones still being written. `con.Log.Observe(fn)` calls `fn` with each new line as it is finished. `fn` runs with the log locked, so it must be quick and must not use the log itself.
