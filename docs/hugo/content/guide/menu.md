---
title: "The command menu"
weight: 30
---

# The command menu

With `Options.Slash` on, typing `/` opens a list of the commands, and it narrows as you type. There is nothing to set up: the menu is made from the commands you [registered]({{< relref "commands" >}}).

<img class="poster" src="../../images/menu.png" alt="The command menu above the prompt, listing each command with its summary">

| Key | In the command menu |
| --- | --- |
| up, down | move, wrapping at the ends |
| tab | complete to the highlighted command |
| enter | run the line if it already names a command, or complete it |
| esc | close the menu, and leave it closed for this word |

## Arguments

After a command and a space, the menu shows that command's usage and the values its `Complete` offers.

<img class="poster" src="../../images/arguments.png" alt="The argument popup for the level command, offering three levels">

Tab or enter inserts the highlighted value and moves on to the next argument. Enter runs the line instead when:

- nothing has been typed for the argument, so a command that only reports, such as `/speed`, never changes anything by accident;
- the value is already typed in full; or
- there is nothing to choose, or only [examples]({{< relref "commands#completion" >}}).

A command with nothing to offer shows a hint in place of values: the first line of its `Help` if it has one.

## Without the slash

With `Options.Slash` off, every line is a command and there is no menu. Tab completes the word, and a second tab lists the choices. The same list appears in slash mode once the menu has been closed with esc.

## Telling whether it is open

`con.Busy()` is true while the menu, the completion list or a reverse search is open, or text is selected. Check it before you use esc for something of your own: see [Putting it in a game]({{< relref "hosting#esc" >}}).
