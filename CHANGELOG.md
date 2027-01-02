# `ntconsole` CHANGELOG

## v0.4.0 (2027-01-01)

Added:

- `Ctx.Remote` reports whether a line came from `Model.Run` and not from the
  prompt, so that a command can refuse it.
- `Registry.Parse` returns the command that a line would run, and its
  arguments, without running it, for a program that judges a line first.
- `remote.Gate` says which lines another process may run, by a rule for each
  command. One without a rule is refused, and the gate judges a line as the
  console will run it, whatever its spelling. It also builds for `js/wasm` and
  TinyGo, which the rest of `remote` doesn't.
- `Ctx.Ask` and `Model.Ask` ask a `Question` at the prompt, which one key
  answers: yes and no, or answers of your own. A key answers once the
  question's last row has been drawn and 400 ms have passed without a key. Esc
  waits only for the 400 ms, and ctrl+c for neither. A key that does nothing
  starts the 400 ms again, also when they were over, so a line typed without a
  pause is no answer unless it begins with one's key. It needs `Model.SetSize`.
  A program calls that with a zero size when it hides the console, so that the
  question has to show again before it can be answered.
  Asking signals `Log.Changed`, so that the program draws the question.
  `Model.Asking` returns the question that shows, `Model.Popup` how many rows
  are taken above the prompt, and `Options.Now` is a clock for tests.
  Only the first row of a question starts at the left edge: the rows its text
  wraps onto are set in by two spaces and those of its body begin with `│ `, so
  that no words in it can pass for a question. A question's rows also fit a
  terminal that counts cells by wcwidth, so that none is cut off its edge. A
  character that shows is drawn in a question even where it joins with others
  into something that counts no cells, as the letter after U+0600 does.
- `Key.Repeat` is set while a held key repeats, so that it doesn't answer a
  question. The key that did does nothing more until it is pressed again, or
  the ctrl+c that dismissed one could quit the program. `teaconsole.KeyFrom`
  sets it from Bubble Tea's `IsRepeat`, which needs a terminal that reports
  repeats and a `View` that asks for them in its `KeyboardEnhancements`. The
  guide shows how under "Questions".
- `Screen.Question` holds the lines of a question. `Layout` draws them above the
  prompt, in place of the list; a renderer that doesn't use `Layout` has to,
  and has to mark their rows too.
- `tinyconsole` draws `|` for `│`, which marks a question's rows, in a font
  that lacks it.
- A `blocks.Console` asks questions too. One that shows ends browsing, takes
  its rows from the blocks, and has the keys but for ctrl+t, a selection's and,
  if it fits, those for scrolling.
- `blocks.Info` has an `About`, drawn after the title as in `inspect · the
  hall`. The row that neighbors share in `Summary` leaves it out, and counts
  their equal titles. A copy of the title's row has it. It is cleaned as a
  question's text is, so that nothing in it hides the rest.

Fixed:

- A line with U+FFFD followed by a combining mark shows the mark too.
- A title that is too long for its row in `blocks` ends with `…`, and so does
  a note. They just stopped, and part of a name could pass for the whole, or
  `6` for `61%`. A note with no room for a character and the `…` is left out.

## v0.3.0 (2027-01-01)

Changed:

- Needs Go 1.27, up from 1.26.
- TinyBubbles v0.4.0 and Bubble Tea v2.4.2. The examples also use Lip Gloss
  v2.1.2 and Booba v0.16.1.

## v0.2.0 (2026-12-27)

Added:

- Package `blocks`: a console whose output is made of blocks, each with a
  title, a state and some text, which open and close with a click or a key.
  `blocks.New` takes the place of `ntconsole.New`. The guide has a page on it,
  and `examples/jobs` shows it.
- `Model.PromptScreen` is `Screen` without the log, for a program that draws
  something else in its place. `Log.Pending` returns the lines still being
  written, `Log.Wake` signals `Changed`, and `Entry.Mark` and `Kind.Role` tell
  how a line is drawn.
- Tiny5 Mono in `tinyconsole` has `▸ ▾ ✓ ✗`. Fonts without them, or without
  `… ↑ ↓ ← ⇢`, get an ASCII stand-in in place of `?`.
- `teaconsole.Copy` takes anything with a `TakeCopy` method, a `Model` as
  before.

Fixed:

- Emoji selectors with no character to join, as after a byte that is not
  UTF-8, were counted as two cells, and a framed row could be drawn one cell
  too wide.

## v0.1.1 (2026-12-23)

Fixed, all found by the new fuzz targets:

- The log kept the control characters U+0080 to U+009F, one of which (U+009B)
  starts a control sequence in some terminals. It drops them like the others.
- A byte that is not UTF-8 took the character after it with it, a control
  character included, so a row could be drawn wider than the screen or disturb
  it. Such a byte is now a character of its own, drawn as `�`, and the log's
  text is always UTF-8.
- A line break in text drawn outside the log, such as a completion's note, was
  drawn as one.
- A zero-width character with nothing before it to join, such as a combining
  accent at the start of a line, joined the frame's edge or widened the
  character before it. It is not drawn.
- `NewFileStore` ran a new entry into the last one when the file did not end in
  a newline, as after an edit by hand.

Added:

- Fuzz targets for the core, `remote` and `tinyconsole`, and benchmarks:
  `task fuzz-smoke`, `task fuzz` and `task bench`.
- A CI workflow: `task ci` on Linux, macOS and Windows, the oldest supported Go,
  the demo and the guide, `task lint`, `task vuln` and a brief run of each fuzz
  target.

Adding a line of plain ASCII to the log is about three times as fast.

## v0.1.0 (2026-12-23)

- First release. An in-game console:
  a line editor with a kill ring, history with reverse search and prefix walk,
  a command registry with tab completion, a slash-command popup and argument
  help, scrollback with selection and copy, an optional rounded frame, remote
  line-in and log-out over a stream, a Bubble Tea adapter (`teaconsole`) and a
  TinyBubbles raster renderer with the Tiny5 Mono font (`tinyconsole`).
- A guide (`docs/hugo`), whose Go examples are compiled and run by the tests.
- Two examples, in a module of their own (`examples`): `hello`, the smallest
  program, and `snake`, a game with a console above it that also runs in the
  browser.
- `task ci` runs gofmt, `go mod tidy -diff`, vet and race tests for the library
  and the examples, the js/wasm build and the TinyGo builds of the core and of
  `tinyconsole`.
