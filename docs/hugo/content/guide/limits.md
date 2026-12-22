---
title: "Limits"
weight: 100
---

# Limits

- **The API may change** before version 1.0. The [changelog](https://github.com/NimbleTerminal/ntconsole/blob/main/CHANGELOG.md) says when it does.
- **The prompt is one line.** It scrolls sideways when the text is longer than the screen.
- **Output is plain text.** Colors and control sequences are removed from it, and so is a carriage return, so a progress bar that redraws its line becomes one long line. Write dots instead, as in [Background work]({{< relref "output#background-work" >}}).
- **The mouse selects from the log, not the prompt,** and a click does not move the cursor.
- **Only the editing keys can be changed.** Those for history, completion and scrolling are fixed.
- **`Int` and `Float` errors count arguments from 0.** The first argument is "argument 0". Return an error of your own where that would confuse people.
- **A copy may not arrive.** Some terminals refuse to let a program write the clipboard, and none say so.
- **The image renderer draws one character to a cell.** An emoji or a wide or combined character shows its first part only, though the columns still line up. The terminal renderer handles them whole.
- **TinyGo and `js/wasm` have no file store and no `remote`.** The rest of the core builds for both.
