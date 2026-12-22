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

## Mouse

| Action | Does |
| --- | --- |
| drag in the log | selects; past the top or bottom it scrolls |
| double click | selects a word, including one like `maps/hall-2.txt` |
| triple click | selects the whole line, however many rows it wraps onto |
| release | copies the selection |
| wheel | scrolls three rows |
| esc, or a click on the prompt | drops the selection |

A selection stays on its text through scrolling, resizing and new output.
