---
title: "Putting it in a game"
weight: 50
---

# Putting it in a game

A console in a game shares its keys, its mouse and its screen. The console leaves those decisions to you. This page covers the usual ones: a console that opens over the game, and one that is always on screen with it, as in [Snake]({{< relref "snake" >}}).

## Who gets the keys

Keep a flag for whether the console is open. While it is, give it every key and act only on the ones it returns:

```go
if g.open {
	if !g.con.Update(k) && k.String() == "`" {
		g.show(false)
	}
	return
}
if k.String() == "`" {
	g.show(true)
	return
}
g.play(k)
```

`show` sets the flag, and tells the console that its [size](#size) has changed.

`Update` returns false for a key the console has no use for. Do not pass those on to the game while the console is open: the player is typing.

### Keys that are always yours

The key that closes the console would normally be typed into it. List such keys in `Options.Reserved` and `Update` always returns them to you:

```go
con, err := ntconsole.New(ntconsole.Options{
	Prompt:   "> ",
	Slash:    true,
	Reserved: ntconsole.Actions{{ID: "console", Keys: []string{"`"}}},
})
```

Keys are named as `Key.String` gives them: `` ` ``, `ctrl+o`, `alt+x`, `shift+up`.

### Esc

Players expect esc to close the console, but it also closes the menu, drops a selection and answers a question. Let those go first:

```go
if k.String() == "esc" && !g.con.Busy() {
	g.show(false)
	return
}
```

### A console that is always on screen

Then there is nothing to open, only a choice of who has the keys. Pick a key to move them, such as shift+tab, which the console has no use for:

```go
if name == "shift+tab" {
	a.typing = !a.typing
	return nil
}
if a.typing {
	if !a.con.Update(k) && name == "ctrl+c" { // on an empty line
		return tea.Quit
	}
	return nil
}
```

Set the frame's `Dim` while the game has them. The console is then drawn faint and without a cursor, so nobody types into it by mistake:

```go
a.frame.Dim = !a.typing
```

A click can move them too: see [Mouse](#mouse).

### Ctrl+C

With text selected, Ctrl+C copies it. While a question shows, it dismisses that. Otherwise it clears the line. On an empty line `Update` returns it to you, so a program can quit on it without losing what someone was typing.

A program that quits with Ctrl+C whatever is typed gives it to the console first all the same, and quits if there is nothing to [copy](#clipboard):

```go
if name == "ctrl+c" {
	a.con.Update(k)
	if cmd, _ := teaconsole.Copy(a.con); cmd != nil {
		return cmd
	}
	return tea.Quit
}
```

This needs every earlier copy to have been taken, after each `Update` and `Mouse`.

## Size

Tell the console how large you draw it whenever that changes, and that it has no size while it is hidden:

```go
func (g *player) size() {
	if g.open {
		g.con.SetSize(g.width, g.height/2, g.frame) // the same numbers you draw it with
	} else {
		g.con.SetSize(0, 0, nil)
	}
}

func (g *player) show(open bool) {
	g.open = open
	g.size()
}
```

It then scrolls by the rows on screen, so a long line that wraps can be read to its end and a page is a page. Without a size it still works, but the scrolling keys move by whole log lines, and no [question](#questions) can be read to its end. So none can be answered, but for one that was read before the size was taken away.

Taking the size away from a hidden console is for the sake of its questions. One that was open when the console closed would count as shown for all that time, and the first key typed when it opens again could answer it before anyone has looked. Once the console has a size again, the question starts anew: no key answers until it has been on the screen for 400 ms.

The console cannot see how large the terminal is. If you draw more rows than it has, so that it cuts off the console's end, give the console no size for as long as that lasts:

```go
if top+rows > height { // the terminal cuts off its end
	g.con.SetSize(0, 0, nil)
} else {
	g.con.SetSize(width, rows, frame)
}
```

Otherwise a question whose end was cut off counts as read, and takes an answer. A console with [blocks]({{< relref "blocks" >}}) shows only its prompt and a question until it has a size again.

## Questions

A command or the program can [ask something]({{< relref "commands#asking-before-doing-it" >}}). The console does most of the work. This is left to you:

- **Ask on the goroutine that owns the console.** A request from elsewhere, such as an AI agent's, arrives on another one. Pass it across as a [remote line]({{< relref "remote#serving" >}}) is, and call `con.Ask` there.
- **Call `SetSize`.** Without a size the console cannot know whether the end of the question was shown, so no key answers it, and the prompt's row says so. Call `SetSize(0, 0, nil)` when you hide the console, or a question left open in it can be answered by the first key typed as it [opens again](#size), and also while the terminal [cuts off the console's end](#size).
- **Show the console if it is hidden,** or give it the keys if it is [always on screen](#a-console-that-is-always-on-screen). A question waits until it is seen:

```go
if _, asking := g.con.Asking(); asking {
	g.show(true)
}
```

- **Ask the terminal which keys repeat,** so that a key held down as the question appears does not answer it. Bubble Tea does so only if your `View` says it:

```go
_, asking := a.con.Asking()
v.KeyboardEnhancements = tea.KeyboardEnhancements{
	ReportEventTypes:           true,
	ReportAllKeysAsEscapeCodes: asking, // a letter's repeats need this one
	ReportAssociatedText:       asking, // and with it, this one
}
```

Leave the first one on. A key can still be held after its answer, and repeats of ctrl+c that are not reported as such would quit your program. Those of a letter are typed into the line then, as the other two are off again. With these set you also get a `tea.KeyReleaseMsg`, so handle `tea.KeyPressMsg` and not `tea.KeyMsg`. Not every terminal [can report repeats]({{< relref "limits" >}}).

- **Report it, if you report your state.** `Asking` is what `hub.State` and `teaconsole.Status` want to know:

```go
_, asking := con.Asking()
hub.State(busy, asking, "")
return status.Update(busy, asking)
```

Do not call `Screen` or `PromptScreen` while the console is hidden, because a question they return counts as shown. To learn how many rows are taken above the prompt, call `con.Popup()`, which does not count.

The console signals `Changed` when it is asked something, and again when the time before the question can be answered is over, so a program that [draws when the log changes]({{< relref "output" >}}) needs nothing more. If `Live` turns false for a reason other than a key, call `con.Log.Wake()`.

To test what you ask without waiting, set `Options.Now` to a clock of your own.

## Mouse

`Model.Mouse` takes the event together with what you drew: the screen, its size and its frame. Coordinates are cells from the console's top-left corner. With Bubble Tea, `teaconsole.MouseFrom` converts them, given where that corner is:

```go
if ev, ok := teaconsole.MouseFrom(msg, x, y); ok && g.open {
	g.con.Mouse(ev, g.con.Screen(), w, h, frame)
}
```

`Mouse` returns false for an event it has no use for, such as a press outside the console, which you can give to whatever is there. Pass it every event all the same, because a drag that begins in the console may leave it.

Where the console and the game are both on screen, a click can also choose which has the keys:

```go
if _, ok := msg.(tea.MouseClickMsg); ok {
	switch at := image.Pt(msg.Mouse().X, msg.Mouse().Y); {
	case at.In(a.conAt):
		a.typing = true
	case at.In(a.boardAt):
		a.typing = false
	}
}
```

A pointer held still past the edge of the log sends no events, though people expect the log to keep scrolling under it. While `con.DragPastEdge()` is true, send the last drag again a few times a second.

## Clipboard

The console asks for a copy when a selection is made, or when a command calls `ctx.Copy(text)`. Your program does the copying. After each `Update` and `Mouse`:

```go
if text, ok := con.TakeCopy(); ok {
	clipboard.Write(text)
}
```

`teaconsole.Copy` does this for a terminal, with the OSC 52 sequence. Some terminals refuse it or ask first, and a program cannot tell.

## Without Bubble Tea

Build the keys yourself. A key that types something carries its text. The others have a code, and modifiers if held:

```go
con.Update(ntconsole.Key{Code: 'a', Text: "a"})
con.Update(ntconsole.Key{Code: 'a', Text: "a", Repeat: true}) // still held down
con.Update(ntconsole.Key{Code: ntconsole.KeyBackspace})
con.Update(ntconsole.Key{Code: 'u', Mod: ntconsole.ModCtrl})
con.Update(ntconsole.Key{Text: "pasted text", Paste: true})
```

Set `Repeat` on the keys that come from holding one down, if you can tell. They do the same as others, except that they never answer a [question](#questions): a player who is holding `y` as it appears has not read it. And after the answer they do nothing, so that a held `y` is not typed and a held ctrl+c does not quit your program.

The core has no terminal code in it, and builds with TinyGo and for `js/wasm`.
