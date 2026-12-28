---
title: "Commands"
weight: 20
---

# Commands

A command is a name, a line or two of help, and a function.

```go
err := con.Registry.Register(ntconsole.Command{
	Name:    "speed",
	Aliases: []string{"sp"},
	Usage:   "speed [STEPS]",
	Summary: "steps a second, 1 to 30",
	Group:   "game",
	Run: func(ctx *ntconsole.Ctx, inv ntconsole.Invocation) error {
		if len(inv.Args) > 0 {
			n, err := inv.Int(0)
			if err != nil {
				return err
			}
			if n < 1 || n > 30 {
				return fmt.Errorf("speed is 1 to 30, not %d", n)
			}
			world.speed = n
		}
		fmt.Fprintln(ctx.Out, "speed", world.speed)
		return nil
	},
})
```

In use:

```
> /speed 20
speed 20
> /sp
speed 20
> /speed 99
speed is 1 to 30, not 99
> /sped
unknown command "sped" — try /help
```

`Register` returns an error for a name or alias already taken, ignoring case, or a command with no `Run`. Names ignore case when typed, too.

`Run` is called inside `Model.Update`, on the goroutine that owns the console, so it can change the program's state without a lock. It should return quickly. For slow work use [`ctx.Go`]({{< relref "output#background-work" >}}).

An error that `Run` returns is logged in the error color. There is no need to print it as well.

## Arguments

Arguments are split as a shell splits them. Quotes group words, and a backslash escapes the next character:

| Typed | `inv.Args` |
| --- | --- |
| `/level Open` | `Open` |
| `/level "Two Rooms"` | `Two Rooms` |
| `/level Two\ Rooms` | `Two Rooms` |
| `/level Two Rooms` | `Two` and `Rooms` |

`inv.Arg(n)` is argument `n`, counted from 0, or `""` when there is none. `inv.Int(n)` and `inv.Float(n)` parse one, and their errors say what was wrong with it. `inv.KV()` separates `key=value` arguments from the rest.

### Free text

A command that takes prose does not want its apostrophes read as quotes. Set `RawArgs` and use `inv.ArgLine`, the text as it was typed:

```go
err := con.Registry.Register(ntconsole.Command{
	Name:    "say",
	Usage:   "say TEXT",
	Summary: "say something to everyone",
	RawArgs: true,
	Run: func(ctx *ntconsole.Ctx, inv ntconsole.Invocation) error {
		world.say(inv.ArgLine)
		return nil
	},
})
```

`/say don't panic` then says `don't panic`. Without `RawArgs` the apostrophe would be an open quote, and an error.

## Completion

`Complete` offers values for the argument being typed. `args` holds the arguments already finished, so its length says which argument this is.

```go
Complete: func(args []string, partial string) []ntconsole.Candidate {
	if len(args) > 0 {
		return nil // only the first argument has values to offer
	}
	return []ntconsole.Candidate{
		{Text: "Open", Note: "no walls"},
		{Text: "Two Rooms", Note: "a wall with two doors"},
	}
},
```

- Return every value you have. The console keeps the ones that start with what was typed, ignoring case. `partial` is there for a command that would rather search something large itself.
- Give a value plainly, even with a space in it. The console adds the quotes when it inserts one, so `/level tw` completes to `/level "Two Rooms"`.
- `Note` is shown beside the value.
- Set `Example` on a value that only shows what the argument looks like, such as `20` for a speed. It is drawn faint, and enter runs the line as typed instead of picking it.

`Complete` runs each time the line changes, so keep it fast.

## Commands that are not always available

`Disabled` returns the reason a command cannot run now, or `""` when it can.

```go
Disabled: func() string {
	if !world.paused {
		return "the game is not paused"
	}
	return ""
},
```

Running it then logs `resume is unavailable: the game is not paused`, and `/help` lists it with the reason.

## Asking before doing it

A command can ask first. `ctx.Ask` shows a question above the prompt, which one key answers:

```go
Run: func(ctx *ntconsole.Ctx, inv ntconsole.Invocation) error {
	name := inv.Arg(0)
	ctx.Ask(ntconsole.Question{
		Text: fmt.Sprintf("Delete the level %q?", name),
		Done: func(answer string) error {
			if answer != "yes" {
				return nil
			}
			if err := world.delete(name); err != nil {
				return err
			}
			fmt.Fprintln(ctx.Out, "deleted", name)
			return nil
		},
	})
	return nil
},
```

While it asks:

```
> /delete "Two Rooms"
Delete the level "Two Rooms"?
y yes · n no
```

and once `y` is pressed, the log has:

```
> /delete "Two Rooms"
Delete the level "Two Rooms"? yes
deleted Two Rooms
```

`Ask` returns at once, so what depends on the answer goes in `Done`. It is called where `Run` is, may do what `Run` may, and an error it returns is logged. Its argument is the ID of the answer, or `""` if the question was dismissed.

- `Body` is more to read, shown under `Text`: the files that would go, say. It keeps its line breaks and is not logged. Each of its rows begins with `│ `, and a row that `Text` wraps onto begins with two spaces. Only the first row of a question starts at the left edge, so words in it that came from elsewhere cannot pass for a question of their own. A console with fewer than 8 cells across, inside a frame if it has one, has no room for this.
- Some characters and control sequences are [removed without a sign]({{< relref "limits" >}}) from what is shown, so write text that came from elsewhere with `%+q` if all of it matters.
- `Answers` replaces yes and no. Each has an `ID` for `Done`, the `Keys` that choose it and a `Label`. One with `Disabled` set is not offered. Give `esc` only to an answer that does nothing, because it does not wait for the question to be read.
- `Live` says whether the question still wants an answer. Once it returns false, the question goes away and `Done` is not called. It must not use the console itself.
- A question asked while another shows waits its turn. The program can ask too, with `con.Ask`.

But for esc and ctrl+c, a key answers only after the end of the question has been shown, so one that is too long for the console has to be scrolled there first. It also takes 400 ms with no key pressed, from when the question first shows and again after each key that does nothing, so that a line typed without a pause does not answer unless it begins with an answer's key. The [keys]({{< relref "keys#questions" >}}) are the same in every program. What the program has to do is under [Questions]({{< relref "hosting#questions" >}}).

## Help

`/help` lists the commands by `Group`, with each `Summary`. `/help NAME` shows a command's `Usage`, its aliases and its `Help`, or its `Summary` if it has no longer text. The `Usage` and `Summary` are also the heading of the [argument popup]({{< relref "menu#arguments" >}}), so they are worth writing.

## Running a line from code

`con.Run("/speed 20")` runs a line as if it had been entered: from a script, a key binding or [another process]({{< relref "remote" >}}). It is marked `⇢` in the log (`Options.RemoteMark` changes that), so that it cannot be mistaken for something typed, and it stays out of the history. The line being typed is left alone.

A program that judges a line before it runs, such as one that takes lines from another program, asks `con.Registry.Parse` for the command that the line names and for its arguments, as the command would get them. It runs nothing. It takes the line without its slash, and does not look at `Disabled`.
