---
title: "Output that opens and closes"
weight: 45
---

# Output that opens and closes

In a log, the long output of one thing buries the rest. Package `blocks` is the same console with output made of blocks. Each has a title, a state and some text, and opens and closes with a click or a key:

```
> /build
▸ ✓ fetch sprites                                  0.6 s
▾ ✗ compile maps                            1 map failed
  hall-1.txt: ok
  hall-2.txt:14: no way out of the room
▸ … pack sounds                                      25%
>
```

`task run-jobs` runs [an example](https://github.com/NimbleTerminal/ntconsole/tree/main/examples/jobs) to try it in.

## Changing over

Make the console with `blocks.New`, and hold a `*blocks.Console` where you held a `*ntconsole.Model`:

```go
con, _ := blocks.New(ntconsole.Options{Prompt: "> ", Slash: true})
```

It has the `Model` inside it, so commands, the menu, history, `remote` and both renderers work as before. What is written to the log shows as plain text, in order with the blocks. Two things to know:

- **Call `con.SetSize` before the first frame,** and when the size changes. Until then only the prompt shows, because blocks cannot be wrapped before the width is known, and no question can be answered.
- **Give keys and mouse events to the console,** not to `con.Model`, which knows nothing of blocks.

## Adding a block

This command shows its work under a title:

```go
Run: func(ctx *ntconsole.Ctx, inv ntconsole.Invocation) error {
	b := con.Feed.Add(blocks.Info{Title: "compile maps", State: blocks.Running})
	ctx.Go(func(io.Writer) {
		err := compile(b) // writes its progress to b
		b.Update(func(i *blocks.Info) {
			i.State, i.Note = blocks.Done, "2.1 s"
			if err != nil {
				i.State, i.Note, i.Open = blocks.Failed, err.Error(), true
			}
		})
	})
	return nil
},
```

`con.Feed` and its blocks can be used from any goroutine, and a change wakes your program as a new line in the log does.

The function given to `Update` runs with the blocks locked, so it should only set fields. If it prints to `ctx.Out` or the log, or uses the feed or a block, the program hangs.

| `Info` | Is |
| --- | --- |
| `Title` | the block's row. Without one, a block is plain text that never closes |
| `About` | drawn after the title: what this one is about, among others with the same title |
| `Note` | drawn at the right end of the row: a time, a percentage, an error |
| `State` | the mark before the title: `Running` …, `Done` ✓, `Failed` ✗, `Skipped` –, or `None` |
| `Open` | whether the block starts open |
| `Role` | the color of the text given to `Write` from then on, in the middle of a line too |

With an `About` a row reads `inspect · the north hall`. A row that is too narrow for all of it is cut at the end of that, and then of the title, and shows `…` there. The note keeps its place, until the rest is down to half of the row. If it still does not fit, it is cut too and ends with a `…` of its own, or is left out where nothing of it would show. So a missing note should mean nothing.

`About` may be what somebody else asked for, so it is cleaned as the text of a [question]({{< relref "commands#asking-before-doing-it" >}}) is, with the same [limits]({{< relref "limits" >}}). Put such text there and not in `Title`, where a control sequence that is not ended can hide the rest.

A block is an `io.Writer`. As in the log, colors and control sequences are removed from the text. For text with colors, such as code or a diff, `Append` adds lines with roles:

```go
b.Append(
	ntconsole.Line{{Text: "- the old door", Role: ntconsole.RoleError}},
	ntconsole.Line{{Text: "+ the new door", Role: ntconsole.RoleAccent}},
)
```

`Replace` puts new lines in place of all the text.

## How much shows

Ctrl+T changes how much shows, and so does `con.SetDetail`:

| | Shows |
| --- | --- |
| `blocks.Normal` | each title, and the text of blocks with `Open` set |
| `blocks.Verbose` | all text |
| `blocks.Summary` | one row for neighbors with titles |

In `Summary`, the build above is:

```
> /build
▸ … fetch sprites, compile maps, pack sounds    1 failed
>
```

`About` is left out of such a row, so that blocks with the same title are counted: `inspect ×3`.

Opening or closing a block by hand counts for more than the level, until another level is chosen. `con.SetOpen` does the same from code, and scrolls to the block it opens.

Once scrolled back, the view holds still. A block in it that grows, or that its `Info` opens, pushes down what is under it.

## Browsing with the keys

Alt+up, or ctrl+o, leaves the prompt and marks the newest block. From there the arrows move, enter opens, and ctrl+c copies. [Keys and mouse]({{< relref "keys#blocks" >}}) has the whole list, and the prompt's row shows the keys that work. Typing goes back to the prompt.

In the middle of a long block, this first shows the block's title. The view returns to where you were reading when you go into the block's lines or leave, unless you scrolled or marked something else.

A [question]({{< relref "commands#asking-before-doing-it" >}}) takes its rows from the blocks, and marks them as it does in a plain console. It ends browsing, and the keys for it do nothing until it is answered. The block stays marked.

A program that quits with ctrl+c gives the console the key first, or it quits where the prompt's row says that the key copies. It then looks whether there is [something to copy]({{< relref "hosting#ctrlc" >}}). `con.Busy()` and `con.Marked()` do not tell, because a block stays marked while you type the next line.

`con.Busy()` is true while browsing and while a block is marked. Check it before you use esc for something of your own, as in [Putting it in a game]({{< relref "hosting#esc" >}}).

## Doing something with a block

After going back to the prompt by typing, the block stays marked until the line has run. So a command can ask which one it is. This is from `/retry` in the example:

```go
b, ok := a.con.Marked()
if !ok {
	return errors.New("mark a step first: alt+up, up and down, then type /retry")
}
```

A command that asks first calls `Marked` before it does, and keeps the block. When the answer comes the line has run, and the mark is gone:

```go
Run: func(ctx *ntconsole.Ctx, inv ntconsole.Invocation) error {
	b, ok := con.Marked()
	if !ok {
		return errors.New("mark a step first, with alt+up")
	}
	ctx.Ask(ntconsole.Question{
		Text: fmt.Sprintf("Skip %q?", b.Info().Title),
		Done: func(answer string) error {
			if answer == "yes" {
				b.Update(func(i *blocks.Info) { i.State = blocks.Skipped })
			}
			return nil
		},
	})
	return nil
},
```

`Marked` also works for a key of your own in `Options.Reserved`.

## Keeping the player's choices

The level of detail, and whether the end of a drag copies, last as long as the console. To keep them between runs, save them when the program closes:

```go
saved, err := json.Marshal(prefs{con.Detail(), con.CopyOnRelease})
```

and set them when it starts:

```go
p := prefs{CopyOnRelease: true} // for the first run
if json.Unmarshal(saved, &p) == nil {
	con.SetDetail(p.Detail)
	con.CopyOnRelease = p.CopyOnRelease
}
```

## What it holds

`Options.LogMax` limits the lines in the blocks too, and titles count. Past it, the oldest lines go. A row under a block's title says how many it has lost, and the title goes with the last of its text. The newest block always keeps its title and a line, so a limit of 1 can hold two. Writing to a block that is gone does nothing.

`con.Clear` and the command `clear` empty both the blocks and the log. A line that another goroutine logs at that moment shows, but `con.Log` may be without it.

[Limits]({{< relref "limits#blocks" >}}) lists what blocks do not do.
