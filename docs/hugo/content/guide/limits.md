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
- **A question needs `SetSize`.** Until the console knows its size, only ctrl+c does anything to one, and the prompt's row says why.
- **A long question can be answered without all of it having been drawn.** What counts is its last row, and ctrl+end, several scrolling keys between two frames, or a flick on a trackpad can jump to that over rows that were never drawn.
- **An answer can be given when its key is not on the screen.** Where the answers do not fit in the prompt's row, it shows its end: the notes in front of them go first, and then the first answers. Keep their labels short.
- **A question in a very narrow console has no marks.** With fewer than 8 cells across, inside a frame if it has one, its rows are not set in or marked, so words in it can be laid out to look like a question of their own.
- **A row can be cut at the edge in a terminal that counts cells another way.** Some count a joined emoji, or a letter with a vowel sign, as wider than the console does, and Bubble Tea counts like that until the terminal says otherwise. A question's rows are wrapped to fit either way, though a very wide character may be drawn in its parts. The log, the prompt and the popup are not, and in a frame the right edge of it may be cut.
- **A question does not show what was removed from it,** and neither does the `About` of a block. A control sequence that is ended goes with all that is in it, which can be any text, while one that is not ended on its line loses only its start. Of the control characters U+0080 to U+009F written as UTF-8, only the character itself goes. Characters without a width, such as U+200B, are not shown either; where one joins with the next into something that counts no cells, as U+0600 does, only the characters with a width are shown. So a program that must show all of a name escapes it first with `%+q`, which escapes everything that is not ASCII. `%q` is not enough: it leaves variation selectors and a few other invisible characters as they are.
- **The first key after a pause can answer a question,** whatever it was meant for. A line typed at one that begins with an answer's key, such as `yes, all of them`, answers it with its first letter. In a line that begins with another key, no letter answers, unless there is a pause of 400 ms before it.
- **A key that is held down can answer a question,** if it was pressed in the last moment before the question showed and its repeats are not reported. Only some terminals can, and only when the program [asks for it]({{< relref "hosting#questions" >}}). The first repeat comes about half a second later, and looks like a new press. Those after it come too quickly to answer.
- **A copy may not arrive.** Some terminals refuse to let a program write the clipboard, and none say so.
- **The image renderer draws one character to a cell.** An emoji or a wide or combined character shows its first part only, though the columns still line up. The terminal renderer handles them whole. What the font lacks is drawn as `?`, in a question too, which can be answered all the same.
- **TinyGo and `js/wasm` have no file store, and of `remote` only the gate.** The rest of the core builds for both.

## Blocks

For a console with [output that opens and closes]({{< relref "blocks" >}}):

- **The keys select whole lines.** Part of a line takes the mouse.
- **`remote` sends the log's lines, not blocks.** Write to the log what a script should see.
- **A line still being written to the log shows below everything,** blocks added since included, and cannot be selected until it ends. End a command's lines before it adds a block. A block's own unfinished line shows in its place.
- **Blocks are not kept between runs,** and neither is which of them are open.
- **A block cannot hold another.**
