# ntconsole

`ntconsole` (`nimbleterminal.dev/ntconsole`) is a small in-game console for the
Nimble Terminal platform: a line editor with a kill ring, history with reverse
search, a command registry with tab completion, scrollback, and renderers. The
core has no UI toolkit in it, so one console serves a terminal program, a
browser canvas and TinyGo/WASM alike.

## TinyGo and WASM

The core package `ntconsole` imports only the standard library and
`github.com/charmbracelet/x/ansi`, and builds with TinyGo
(`tinygo build -target wasm ./internal/tinycheck`) and with
`GOOS=js GOARCH=wasm`. Host toolkits sit in subpackages that import them:

- `ntconsole/teaconsole` adapts Bubble Tea v2 (this README's example).
- `ntconsole/tinyconsole` draws with TinyBubbles (the only package that imports it; `tinygo build -target wasm ./internal/tinycheck/raster` covers it).

History stores are chosen by build tag: a file store (`!js && !tinygo`), a
`localStorage` store (`js`), and a memory store that always builds.

## A minimal Bubble Tea program

```go
package main

import (
	"fmt"
	"os"

	tea "charm.land/bubbletea/v2"

	"nimbleterminal.dev/ntconsole"
	"nimbleterminal.dev/ntconsole/teaconsole"
)

type app struct {
	con           *ntconsole.Model
	width, height int
}

func (a *app) Init() tea.Cmd { return teaconsole.Wait(a.con.Log) }

func (a *app) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		a.width, a.height = msg.Width, msg.Height
		a.con.SetSize(a.width, a.height, nil) // so it scrolls by the rows drawn
	case teaconsole.ChangedMsg:
		return a, teaconsole.Wait(a.con.Log) // re-arm
	case tea.PasteMsg:
		a.con.Update(teaconsole.PasteFrom(msg))
	case tea.KeyPressMsg:
		if !a.con.Update(teaconsole.KeyFrom(msg)) && msg.String() == "ctrl+c" {
			return a, tea.Quit // ctrl+c on an empty line, nothing selected
		}
	case tea.MouseMsg:
		if ev, ok := teaconsole.MouseFrom(msg, 0, 0); ok {
			a.con.Mouse(ev, a.con.Screen(), a.width, a.height, nil)
		}
	}
	cmd, _ := teaconsole.Copy(a.con) // a selection or a command asked to copy
	return a, cmd
}

func (a *app) View() tea.View {
	v := tea.NewView(ntconsole.RenderTerm(a.con.Screen(), a.width, a.height, ntconsole.DefaultTermTheme()))
	v.MouseMode = tea.MouseModeCellMotion // presses, and motion while a button is held
	return v
}

func main() {
	con, err := ntconsole.New(ntconsole.Options{
		Prompt: "> ",
		Slash:  true,
		Store:  ntconsole.NewFileStore("history.txt", 500),
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "history:", err) // the model still works
	}
	_ = con.Registry.Register(ntconsole.Command{
		Name:    "greet",
		Usage:   "greet NAME",
		Summary: "say hello",
		Run: func(ctx *ntconsole.Ctx, inv ntconsole.Invocation) error {
			fmt.Fprintf(ctx.Out, "hello, %s\n", inv.Arg(0))
			return nil
		},
	})
	con.OnText = func(ctx *ntconsole.Ctx, text string) { fmt.Fprintln(ctx.Out, "you said:", text) }
	if _, err := tea.NewProgram(&app{con: con}).Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
	}
}
```

`Model.Update` returns false for keys the host should handle: ones listed in
`Options.Reserved`, keys the editor does not bind, and ctrl+c on an empty line
with no text selected.
`teaconsole.Wait` wakes the program when something writes to the log from
another goroutine; re-arm it after every `ChangedMsg`.

A log writer streams: the text it has written since its last newline shows at
once as a provisional last line (in the writer's own style) and grows with each
write, which also wakes the host; the newline turns it into an ordinary line.
Partial lines of several writers show in the order they began, do not count
against the log's capacity, and are dropped by `Log.Clear`.

## The model

`ntconsole.New(Options)` returns a `*Model` that holds an `Editor`, a `History`,
a `Registry`, a `Log` and a completion `List`, all exported so a host can
configure them.

- `Update(Key) bool` applies one key. Hosts translate their own events into
  `ntconsole.Key` (`teaconsole.KeyFrom` and `PasteFrom` do it for Bubble Tea).
- `SetSize(w, h, frame)` tells the model the size it is drawn at, so that the
  scrolling keys move the log by the rows on screen: a line that wraps onto more
  rows than fit can be read whole, pgup and pgdown skip nothing, and the oldest
  page stays a full one. Call it when the size changes. Without it those keys move
  by entries, and pgup and pgdown by `Model.PageSize` of them.
- `Screen() Screen` returns what to draw, as semantic lines and a cursor offset,
  with no wrapping and no colors.
- `Ctx() *Ctx` is the context commands run with. `Out` and `Err` write to the
  log, `Host` is `Options.Host`, and `Go(fn)` runs `fn` on a goroutine with a
  log writer. The log and these writers are safe to use from any goroutine;
  everything else belongs to the UI goroutine. `Out` and `Err` are for output
  written synchronously inside `Run` (the model flushes them after each
  submitted line); background work should use `ctx.Go`.
- `OnText` receives lines that are not commands.

Errors from `New` are only history load errors. The model still works, and the
error is also in the log.

## Slash commands

With `Options.Slash` on, a line starting with `/` is a command (`/load
standard`) and any other line goes to `OnText` as prompt text. With it off,
every line is dispatched. `Registry.Dispatch` itself always takes a line without
the slash. `help` and `clear` are built in.

A command's arguments are split as a shell splits them, by `Split`: quotes and
backslashes group and escape. A command that takes free text (`/say don't
panic`) sets `Command.RawArgs`, and gets the text as typed in
`Invocation.ArgLine`. A `Complete` func gives values plainly: one with a space or
a quote in it, such as `New Folder`, is inserted in quotes, so it is one argument.

With Slash on the model also runs a command menu: while the line is a lone
command word (it starts with `/` and has no space) and the menu has not been
dismissed, it lists the commands whose name or an alias starts with the word
(case-insensitive, sorted by name), each as `/name` with its `Summary`.
`Busy()` is true while it is open. A host draws it from `Screen.ListTitle` (the
title line) and `Screen.List` (the rows, or one muted "(no matching commands)"
row); `Layout` caps the popup at 12 rows (title and 11 commands, windowed
around the highlight) and never takes more rows than the screen can spare, so
the log shrinks first. Enter on a word that already names a command or alias
runs it (`/date` is one enter); on a partial word it completes to `/name `,
and tab always completes.

Once the command word is complete (`/name ` naming a registered command or
alias, with the cursor past it) the menu becomes an argument popup. Its title
is the command's `Usage` (with a leading `/`), ` · ` and its `Summary`; its
rows are `Registry.Complete`'s candidates for the word under the cursor (the
command's `Complete` func, filtered live by prefix), each with its `Note`. A
command with no `Complete`, or no candidates for the word, shows the title and
one muted row: `(no arguments — enter runs it)` for a command with no
`Complete` whose `Usage` is only its name, else the first line of its `Help`,
or `(type a value)`. A `Candidate` with `Example` set is drawn muted and never
highlighted by default (enter then runs the line as typed; tab takes the first
candidate; up/down moves onto an example, after which enter inserts it). A
candidate that is the word already typed in full is highlighted before any
other, so enter never swaps a word for a longer one listed first. The
highlight is also hidden while nothing is typed for the word, so enter on
`/name ` runs the line (a status query never changes state by accident); tab
and the first up or down bring the candidates in. With no candidates up and
down fall through to the history. Tab or enter
inserts the highlighted candidate in place of the word, plus a space, and the
popup refreshes for the next argument; enter submits instead when the
highlighted candidate is the word already typed in full, nothing is
highlighted, or there are no candidates. Esc closes it until the command word changes or the line is
cleared. `Busy()` is true while it is open. In Slash mode this popup replaces
the tab-tab completion list, which is left for a dismissed popup and for
hosts without Slash.

## Keys

| Keys | Action |
| --- | --- |
| left, right, ctrl+b, ctrl+f | move by character |
| alt+b, alt+f | move by word |
| home, end, ctrl+a, ctrl+e | start and end of line |
| backspace, delete, ctrl+d | delete a character |
| ctrl+w, alt+d | delete a word back or forward (into the kill ring) |
| ctrl+u, ctrl+k | kill to start or end of line |
| ctrl+y, alt+y | yank, then cycle the kill ring |
| enter | submit |
| ctrl+c | with text selected, copy it and clear the selection; else clear the line; on an empty line it is left to the host |
| up, down | history, keeping the line being typed; with text typed, only the entries that start with it (case-sensitive), newest first; a recalled line that is edited or cleared starts a new walk |
| ctrl+r | reverse search: type a query, ctrl+r for the next match, enter to take it, esc to cancel |
| up, down, enter or tab, esc | in the slash menu: move (wrapping), complete the line to `/name ` (enter runs a word that already names a command), close it (esc keeps it closed until the `/` word is abandoned); with no match enter submits the line and tab closes the menu. Other keys edit the line and refilter, and a space after a command opens its argument popup |
| up, down, enter or tab, esc | in the argument popup: move (wrapping), insert the highlighted candidate and a space (nothing is highlighted for an empty word or only examples: then enter submits and tab takes the first; enter also submits when the candidate is the word already typed, or there are no candidates, when tab does nothing and up/down walk the history), close it until the command word changes. Other keys edit the line and refilter |
| tab | complete: one match is inserted with a space; several insert their common prefix, and a second tab opens the list |
| up, down, tab or enter, esc | in the completion list: move, accept, close |
| pgup, pgdown | scroll the log by a page |
| shift+up, shift+down | scroll the log by one row |
| ctrl+home, ctrl+end | oldest page; back to following new output (entering a line does that too) |
| esc | with text selected, clear the selection (before anything else esc does) |

The editor's bindings are an `EditorKeyMap` and can be changed. A paste goes in as
one line, each run of line breaks in it a space.

## Selection and copy

The console selects text in its log with the mouse. A host converts its
pointer events to `ntconsole.Mouse` (`MousePress`, `MouseDrag` and
`MouseRelease` of the primary button, `MouseWheelUp` and `MouseWheelDown`)
with `X` and `Y` the cell from the top-left of the console's own area, frame
included, and passes them with the `Screen`, size and `Frame` it drew:
`Model.Mouse(ev, screen, w, h, frame) bool`, false for an event it did not
use (a press outside the area, motion with no drag going). The hit-test runs
the same `Layout`, so it agrees with what was drawn. `teaconsole.MouseFrom(msg,
x0, y0)` converts Bubble Tea mouse messages for a console at `(x0, y0)`.

- A press on the log and a drag select from cell to cell; a second press on
  the same cell within half a second selects a word (letters, digits and
  `_-.:/@~+#%`, or a run of spaces; any other character alone), a third the
  whole line. Dragging above or below the log scrolls it a row per event;
  `DragPastEdge()` tells a host to resend the last drag on a timer while the
  pointer rests there.
  A press on the prompt or the frame clears the selection. The wheel scrolls
  the log three rows.
- The selection is anchored in the log's logical lines (a line's id, given
  when the line begins, a writer's unterminated line at its first byte, and
  kept when its newline lands, and a byte offset into its text), not screen
  rows, so it survives scrolling, resizing and new output, a streaming line's
  included; lines evicted from the ring drop out of it, and a selection with
  none of its lines left ends. Only the log is selectable, not the prompt
  line.
- `Selection() (text, ok)` is the selected text: each line's selected part,
  trailing spaces trimmed, joined by newlines; a wrapped line is one line
  and a writer's unterminated line is taken as it stands. `ClearSelection()`
  drops it, `HasSelection()` tells. `Busy()` is true while there is one, and
  esc clears it before it closes a menu or a host unfocuses the console.
- `Screen` draws the selected part of each log line in `RoleSelection`:
  reversed in `DefaultTermTheme`, and in tinyconsole the `Selected` style
  (TinyBubbles has eight styles). A `Dim` frame keeps it.
- Copying is the host's: a release with text selected, or a command calling
  `Ctx.Copy(text)`, requests a copy, and `Model.TakeCopy() (text, ok)` takes
  it. `teaconsole.Copy(model)` returns Bubble Tea's `SetClipboard` command
  (OSC 52) and the text; whether the terminal allows clipboard writes cannot
  be known. `Log.Entries()` gives the entries for commands that copy a part
  of the log.

## Driving a console from another process

`ntconsole/remote` (native only: no files for js/wasm or TinyGo) lets another
process send lines to a console and read back its log, over a
`net.Listener` the host chooses (a Unix socket in a private directory: the
protocol has no authentication). The host implements `remote.Host`:
`Submit(line) error` runs a line as if typed and entered, or refuses it with a
reason the client is sent, and `Subscribe()` gives the events to send. A
`remote.Hub` makes those: `FollowLog(log)` publishes every line the log
commits (`Log.Observe`) with its kind and a number, `State(busy, asking,
note)` publishes the host's state when it changes, and each subscriber has
a bounded queue, so a client that falls behind is dropped and the host never
waits. `Model.Run(text)` runs a line from elsewhere as an entered one
(dispatch or `OnText`) without touching the line being typed: it is echoed
as a `KindRemote` line (muted) that starts with `Options.RemoteMark`
(default `⇢ `) on every row it wraps onto (`Log.AddMarked`), and is not
added to the history; a typed line's echo shows the mark as `?`. Request
text with a line break, a control character (C0, DEL, C1) or a bidirectional
control is refused, and a client silent for `IdleTimeout` (10 minutes; a
ping counts) is dropped.

`(&remote.Server{App: "game"}).Serve(ctx, listener, host)` serves clients
(at most 4 at once, request lines up to 16 KiB) until ctx ends;
`remote.Dial(path)` is the client, with `Send(line)`, `Ping()` and
`Events()`. The protocol is newline-delimited JSON: the server's hello
`{"v":1,"app":"game","protocol":"ntconsole.remote/v1"}`, then requests `{"op":"line","text":"/load","id":"1"}`
and `{"op":"ping"}`, and events `ack`, `refused` (with a `reason`), `log`
(`kind`, `text`, `seq`), `state` (`busy`, `asking`, `note`) and `pong`; see the
package doc.

A request may include a JSON number or string as its `id`. The server
echoes it unchanged on `ack`, `refused` or `pong`. Invalid IDs are omitted.
Every refusal includes a human-readable `reason` and a stable `code`.

| Code | Meaning |
| --- | --- |
| `bad_request` | Malformed request, invalid ID or text, oversized line, or unknown operation |
| `busy` | The host declined the submitted line |
| `full` | The server has no room for a new client and closes the connection |

A terminal host can keep a `teaconsole.Status{App: "game"}` and return
its `Update(busy, asking)` command from Bubble Tea initialization and
updates. It emits OSC 7501 with `id=console` on state changes. A question
reports `blocked` even during work. Otherwise the state is `working` or
`idle`. This lets `ntrecord ctl wait --status state=blocked` observe a
question without opening a console socket.

## Screen and renderers

`Screen` holds the log lines (`Log`, with `Following` false while scrolled
back), the open completion or menu rows (`List`, with the menu's title in `ListTitle`), and the `Prompt` line with `Cursor`, a
byte offset into `Prompt.Text()`. A `Line` is a list of `Span`s, each with a
semantic `Role` (normal, accent, selected, muted, error, echo, prompt, cursor,
and selection for the mouse selection).
Wrapping and horizontal scrolling belong to renderers, never the core.

`RenderTerm(screen, w, h, theme)` is the terminal renderer. It returns exactly
`h` lines of display width at most `w`: the prompt on the bottom row, scrolled
sideways to keep the cursor cell visible (it never splits a wide grapheme), up
to six list rows above it (a title row and up to eleven with the slash menu), with notes right-aligned, and the log filling the rest
from the bottom up, wrapped by display width, with a `-- more below --` row when
scrolled back. A `TermTheme` maps each role to an ANSI 256-color `Style`;
`DefaultTermTheme()` is the stock one.

### Frame

A `*Frame` (`&ntconsole.Frame{Title: "console"}`) puts an optional rounded box
around the console: `╭ ╮ ╰ ╯` corners with `─` and `│` edges, all `RoleMuted`,
and the title (`RoleAccent`) set into the top edge as `─ title ─`, cut to fit.
`LayoutFramed(screen, w, h, frame)` and `RenderTermFramed(screen, w, h, theme,
frame)` lay the content out inside, at `(w-2)×(h-2)` by the rules of `Layout`;
`frame.Inner(w, h)` is that inner size. A nil frame is `Layout` exactly, and
under 10 columns or 5 rows no frame is drawn, so the content is not squeezed
out. A frame with `Dim` set draws every span `RoleMuted`, the title, the content
and the cursor too, for a console shown that does not have the keys.
`tinyconsole.FillFramed` and `DrawFramed` take the same frame; the raster
frame sits on the panel's outer cells, so the text is a cell in from the
panel's edge.

## Renderers

A renderer turns a `Screen` into a picture. The cell renderers share one
layout, `Layout(screen, w, h)`, which returns the `h` rows of at most `w` cells that
`RenderTerm` draws (prompt, list and menu title, wrapped log, more-below marker), so they agree
on what is where.

- **Terminal**: `RenderTerm` (above), ANSI text for a Bubble Tea view or any
  terminal.
- **TinyBubbles raster**: `tinyconsole`. `tinyconsole.Fill(buffer, screen, font)`
  fills a TinyBubbles `Buffer` from `Layout`, with a role as the cell's
  `StyleID` (the first four roles are TinyBubbles' Normal, Accent, Selected and
  Muted) and the cursor as `StyleID(RoleCursor)`. `Theme()` colors the eight
  styles like `DefaultTermTheme` on a dark panel. `tinyconsole.RGBA` is a
  `drivers.Displayer` that paints an `image.RGBA`, scaling each pixel to a
  block and blending the panel color with an alpha so the picture shows
  through. `Draw(img, rect, screen, scale, alpha)` does all of it, for example
  from a post-process pass over a rendered frame; `FillFramed` and
  `DrawFramed` add a `Frame`. Its font is `Tiny5Mono()`,
  [Tiny5 Mono](https://github.com/Gissio/font_Tiny5Mono) by Stefan Schmidt
  (SIL Open Font License 1.1; see `tinyconsole/fonts/`) in a 6×9 cell: ASCII,
  Latin-1, General Punctuation, Arrows, the minus sign, Box Drawing and Block
  Elements, compiled into a bitmap table (`go generate ./tinyconsole`
  regenerates it from the BDF). A rune the font lacks is drawn as an ASCII
  stand-in (`·` as `.`, `—` as `-`, `→` as `>`, ...) or `?`. TinyBubbles draws
  one rune per cell, so a wide or combining grapheme shows its first rune plus
  blank padding cells (columns stay aligned).
- **nttypeset**: a proportional-font renderer, later.

## Layout

| Path | Contents |
| --- | --- |
| `key.go`, `text.go` | `Key`, `Role`, `Span`, `Line` |
| `editor.go`, `keymap.go` | line editor and its key map |
| `history.go`, `store_*.go` | history and its stores |
| `command.go`, `invocation.go`, `complete.go` | registry, argument parsing, completion |
| `list.go`, `menu.go`, `log.go` | completion list, slash menu, scrollback |
| `scroll.go` | scrolling by the rows drawn |
| `selection.go` | mouse selection, copy requests |
| `model.go`, `term.go`, `frame.go` | the model, `Screen`, `Layout`, `RenderTerm`, `Frame` |
| `teaconsole/` | Bubble Tea adapter |
| `remote/` | drive a console from another process (native only) |
| `tinyconsole/` | TinyBubbles raster renderer and the Tiny5 Mono font (`fonts/`, `internal/bdfgen`) |
