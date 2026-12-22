---
title: "Snake, the example"
weight: 95
---

# Snake, the example

A small game with a console above it. An autopilot plays until you steer, so you can type a command and watch it take effect.

[**Play it in your browser**](https://nimbleterminal.github.io/ntconsole/), or in a terminal from the repository's root:

```sh
go -C examples run ./snake
```

<img class="poster" src="../../images/arguments.png" alt="The console above the snake game, completing the name of a level">

## Things to try

| Type | To see |
| --- | --- |
| `/` | the command menu; from the game, it moves the keys to the console too |
| `/level tw`, then tab | completion of a name with a space in it |
| `/speed` | a command that reports, with its examples drawn faint |
| `/pause`, then `/resume 5` | output from a goroutine, on a line that grows |
| `/resume` while playing | a command that says why it is not available |
| `/stats copy` | a command that writes the clipboard |
| any text | the text put up as a sign |
| up arrow, ctrl+r | history, still there the next time you run it |

The console has the keys at first. Shift+tab, or a click on the other cell, moves them to the game and back, and the cell without them is dimmed. In the game the arrow keys or WASD steer, space pauses and `q` quits. Once you have steered, the snake waits while you type.

The console gets the rows the board leaves. In a terminal too small for both, the board is drawn at half size.

## Where things are

| File | Holds |
| --- | --- |
| [`game.go`](https://github.com/NimbleTerminal/ntconsole/blob/main/examples/snake/game.go) | the game, which knows nothing of the console |
| [`console.go`](https://github.com/NimbleTerminal/ntconsole/blob/main/examples/snake/console.go) | the console's options and commands |
| [`main.go`](https://github.com/NimbleTerminal/ntconsole/blob/main/examples/snake/main.go) | the program: who gets each key, and what is drawn |
| `store.go`, `store_js.go` | where history is kept, natively and in a browser |

In `main.go`, `key` and `mouse` sort the input between the console and the game, `place` divides the screen, and `View` draws the two cells. [Putting it in a game]({{< relref "hosting" >}}) explains the parts.

## A countdown in the background

`/resume 5` counts down and then resumes the game. The counting is done by `ctx.Go`, on a goroutine that may write to the log but must not touch the game. When it is finished it sends on a channel:

```go
fmt.Fprintln(out, "go")
a.resume <- going
```

The game reads the channel on its next tick, on its own goroutine, where changing the game is safe:

```go
select {
case countdown := <-a.resume:
	if countdown.Err() == nil { // not cancelled since
		a.game.paused = false
	}
default:
}
```

`going` is a context, so `/pause` can cancel a countdown that is still running.
