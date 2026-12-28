---
title: "Drawing"
weight: 60
---

# Drawing

`con.Screen()` is what there is to draw: lines of text marked with what they are, not how they look. A renderer wraps them to a size and gives them colors.

A console with [blocks]({{< relref "blocks" >}}) is drawn in the same ways, but it wraps its output itself. So it must be told its size with `con.SetSize`, using the numbers and the frame you draw it with, before the first frame and whenever they change.

## In a terminal

`RenderTerm` returns exactly `h` lines, none wider than `w` cells, with the prompt on the last. To drop the console over a game, draw the game's rows and replace the ones it covers:

```go
screen := ntconsole.RenderTermFramed(con.Screen(), w, rows, ntconsole.DefaultTermTheme(), frame)
copy(view, strings.Split(screen, "\n"))
```

### Frame

A frame is a rounded box with a title in its top edge:

```go
frame := &ntconsole.Frame{Title: "console"}
```

The text inside loses two columns and two rows to it. Under 10 columns or 5 rows the frame is left out. Set `Dim` to draw everything faint, for a console that is on screen while the keys go elsewhere. A nil frame means none, everywhere one is taken.

### Colors

A theme has a style for each role. Start from the default and change what you like:

```go
theme := ntconsole.DefaultTermTheme()
theme[ntconsole.RolePrompt] = ntconsole.Style{Bold: true, FG: ntconsole.Color{Set: true, ANSI256: 214}}
```

| Role | Is | By default |
| --- | --- | --- |
| `RoleNormal` | the line being typed, and output | plain |
| `RoleAccent` | titles | blue |
| `RoleSelected` | the highlighted choice | bold |
| `RoleMuted` | notes, notices, the frame | faint |
| `RoleError` | errors | red |
| `RoleEcho` | lines entered | grey |
| `RolePrompt` | the prompt | bold green |
| `RoleCursor` | the cursor | reversed |
| `RoleSelection` | selected text, and a marked block | reversed |

## On an image

`tinyconsole` draws the same console onto an `image.RGBA`, over whatever is there. Here it covers the top half of a rendered frame:

```go
top := image.Rect(0, 0, img.Rect.Dx(), img.Rect.Dy()/2)
con.SetSize(top.Dx()/(6*scale), top.Dy()/(9*scale), frame)
err := tinyconsole.DrawFramed(img, top, con.Screen(), scale, 200, frame)
```

`scale` is how many image pixels make one pixel of the font, whose cells are 6 by 9. The number before `frame` is the panel's opacity, from 0 to 255; the text is always solid. Draw it last, each time the picture beneath changes.

To drive a small display directly, `tinyconsole.FillFramed` lays the console out in a TinyBubbles `Buffer`, which any of its drivers can paint.

The font is Tiny5 Mono, which covers ASCII, Latin-1, common punctuation, arrows, box drawing, block elements and the marks ▸ ▾ ✓ ✗. Other characters become a plain stand-in or `?`.

## Your own renderer

`Layout` and `LayoutFramed` do the wrapping and leave the drawing to you. They return `h` rows of spans, each with its text and role:

```go
for y, row := range ntconsole.LayoutFramed(con.Screen(), w, h, frame) {
	x := 0
	for _, span := range row {
		drawText(x, y, span.Text, colors[span.Role])
		x += ansi.StringWidth(span.Text)
	}
}
```

The two renderers above are built on it, and so is the mouse, so a click lands on what was drawn.

A screen's `Question` holds the lines of a question being asked. `Layout` wraps them and draws them above the prompt, in place of the list and its title. `Layout` also marks the rows, so that words in a question cannot be laid out to look like the start of one: only the first row of the first line starts at the left edge. A row that line wraps onto starts with two spaces, and every row of the other lines, empty ones too, with `│ ` in `RoleMuted`. The marks take two cells from the width a row is wrapped to, and a row of fewer than 8 cells has none.

Terminals don't agree on how wide some characters are: one that counts by wcwidth gives a joined emoji or a vowel sign more cells than one that counts by graphemes. `Layout` wraps a question's rows so that they fit either way, and no words are cut off the edge of one.

A renderer that doesn't use `Layout` has to draw the lines itself, and mark their rows the same way.

To draw something of your own above the prompt in place of the log, take `con.PromptScreen()`, which has the prompt and the open menu or question, and set its `Log`.
