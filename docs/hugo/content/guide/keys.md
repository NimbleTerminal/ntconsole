---
title: "Keys and mouse"
weight: 80
---

# Keys and mouse

## Editing

| Keys | Do |
| --- | --- |
| left, right, ctrl+b, ctrl+f | move by a character |
| alt+b, alt+f | move by a word |
| home, end, ctrl+a, ctrl+e | go to the start or end of the line |
| backspace, delete, ctrl+d | delete a character |
| ctrl+w, alt+d | delete the word before or after |
| ctrl+u, ctrl+k | delete to the start or end of the line |
| ctrl+y, alt+y | put back what was deleted, then step through earlier deletions |
| enter | enter the line |
| ctrl+c | copy the selected text and drop the selection, or clear the line; on an empty line it is the program's |

A paste goes in as one line, with a space for each line break.

These are the fields of `con.Editor.KeyMap`, so a program can change them:

```go
con.Editor.KeyMap.DeleteWordBack = ntconsole.Binding{"ctrl+w", "alt+backspace"}
```

The keys below are fixed.

## History

| Keys | Do |
| --- | --- |
| up, down | step through earlier lines; with text typed, only those that start with it, in the same case |
| ctrl+r | search backwards: type to narrow, ctrl+r for the next match, enter to take it, esc to give up |

## Completion

| Keys | Do |
| --- | --- |
| tab | complete the word; when there are several choices, a second tab lists them |
| up, down, enter, esc | move in the [menu]({{< relref "menu" >}}) or list, accept, close |

## Scrolling

| Keys | Do |
| --- | --- |
| pgup, pgdown | a page |
| shift+up, shift+down | a row |
| ctrl+home, ctrl+end | the oldest page, or back to the newest |

Scrolled back, the view holds still while output arrives below it, and its last row says there is more. Entering a line returns to the newest output.

## Questions

While a [question]({{< relref "commands#asking-before-doing-it" >}}) shows, it has the keys:

| Keys | Do |
| --- | --- |
| the key of an answer | answer, once the end of the question has been shown; a capital counts as the small letter, unless it has an answer of its own |
| esc | drop a selection; or else give the answer that has esc, or dismiss the question, read to its end or not |
| ctrl+c | copy a selection; or else dismiss the question, at any time |
| those for scrolling | scroll the question if it does not fit, or else the log |
| any other, or a paste | nothing |

But for ctrl+c and scrolling, a key pressed in the first 400 ms does nothing. Then and later, any key that does nothing here, a paste too, starts the 400 ms again, so that a line typed without a pause does not answer unless it begins with an answer's key. The answers are faint until they can be given. A key that repeats because it is held down only scrolls, and the key that answered or dismissed does nothing more until it is pressed again. Both need a program that [asks for repeats]({{< relref "hosting#questions" >}}) and a terminal that reports them: any others are like new presses. If a question goes away by itself, because nobody needs the answer any more, the first key after that does nothing, since it may have been meant for the question.

The line being typed comes back afterwards, with its menu, list or search.

## Mouse

| Action | Does |
| --- | --- |
| drag in the log | selects; past the top or bottom it scrolls |
| double click | selects a word, including one like `maps/hall-2.txt` |
| triple click | selects the whole line, however many rows it wraps onto |
| release | copies the selection |
| wheel | scrolls three rows; if a question shows that does not fit, it scrolls that, and by no more than a page |
| esc, or a click on the prompt | drops the selection |

A selection stays on its text through scrolling, resizing and new output.

## Blocks

A console with [output that opens and closes]({{< relref "blocks" >}}) has all of the above. At the prompt, these are added:

| Keys | Do |
| --- | --- |
| alt+up, ctrl+o | browse the blocks, from the newest in view |
| ctrl+t | change how much shows: normal, verbose, summary |
| esc | drop the mark from a block that is still marked, once no menu, list or search is open |

While browsing, one block is marked, and the prompt's row shows the keys that work:

| Keys | Do |
| --- | --- |
| up, down | the block before or after; down from the last goes back to the prompt |
| enter | opens or closes the block, once it has text |
| right | opens the block; when it is open, goes into its lines |
| up, down in the lines | the line before or after |
| left | from the lines, back to the block; from the block, closes it |
| shift+up, shift+down | select whole lines, across blocks too |
| ctrl+c | copy the lines selected, the marked line or the block's text, and go back to the prompt |
| esc | go back a step: selection, lines, block, prompt |
| pgup, pgdown, ctrl+home, ctrl+end | scroll |
| anything else | goes back to the prompt, which gets the key; a search that was open there ends |

A [question](#questions) that shows ends browsing and has the keys as above, so those for scrolling move the blocks while it fits. Ctrl+t still changes how much shows. The block stays marked.

The mouse adds:

| Action | Does |
| --- | --- |
| click on a title | opens or closes the block, once it has text |
| click on "more below" | goes to the newest output |
| drag from a title | selects titles and text, across blocks |

The keys for browsing and for the level of detail can be changed:

```go
con.Keys.Detail = ntconsole.Binding{"alt+t"}
```
