// Copyright (c) 2026 Neomantra Corp.

// Command jobs is a console whose output is made of blocks: the steps of a
// build, each with a title, a state and what it wrote.
//
// It hosts the console as ../hello does. What differs is that the console
// comes from blocks.New, and that /build adds blocks to its Feed and writes to
// them from goroutines. The guide's page on blocks explains it.
package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"time"

	tea "charm.land/bubbletea/v2"

	"nimbleterminal.dev/ntconsole"
	"nimbleterminal.dev/ntconsole/blocks"
	"nimbleterminal.dev/ntconsole/teaconsole"
)

const intro = `jobs: a console whose output opens and closes

Try:
  /build          four steps at once, one of which fails
  a click         on a title opens or closes it
  alt+up, ctrl+o  goes up into the output: enter opens, ctrl+c copies
  ctrl+t          shows more, or less
  /retry          runs the marked step again: mark it, then type this
  /quests         a list with colors

/help lists the commands. Ctrl+C on an empty line quits.
`

// step is one part of the build. It writes what it does to its block, and
// waits where real work would take time.
type step struct {
	name string
	run  func(b *blocks.Block, retry bool, wait func(tenths int)) error
}

var steps = []step{
	{"fetch sprites", func(b *blocks.Block, _ bool, wait func(int)) error {
		for _, name := range []string{"hero.png", "doors.png", "water.png"} {
			wait(2)
			fmt.Fprintln(b, "fetched", name)
		}
		return nil
	}},
	{"compile maps", func(b *blocks.Block, retry bool, wait func(int)) error {
		wait(7)
		fmt.Fprintln(b, "hall-1.txt: ok")
		wait(7)
		if retry {
			fmt.Fprintln(b, "hall-2.txt: ok")
		} else {
			fmt.Fprintln(b, "hall-2.txt:14: no way out of the room")
		}
		wait(7)
		fmt.Fprintln(b, "hall-3.txt: ok")
		if !retry {
			return errors.New("1 map failed")
		}
		return nil
	}},
	{"pack sounds", func(b *blocks.Block, _ bool, wait func(int)) error {
		for n := range 100 {
			b.Update(func(i *blocks.Info) { i.Note = fmt.Sprintf("%d%%", n) })
			if n%10 == 0 {
				fmt.Fprintf(b, "packed effects-%02d.ogg\n", n/10)
			}
			wait(1)
		}
		return nil
	}},
	{"write the index", func(b *blocks.Block, _ bool, wait func(int)) error {
		wait(4)
		fmt.Fprintln(b, "13 files")
		return nil
	}},
}

type app struct {
	con   *blocks.Console
	w, h  int
	tenth time.Duration // how long a step waits for a tenth of a second
}

// start runs s in the background. Its text goes under b's title, and the mark
// and the note on the title tell how it went.
func (a *app) start(ctx *ntconsole.Ctx, b *blocks.Block, s step, retry bool) {
	wait := func(tenths int) { time.Sleep(time.Duration(tenths) * a.tenth) }
	ctx.Go(func(io.Writer) {
		began := time.Now()
		err := s.run(b, retry, wait)
		b.Update(func(i *blocks.Info) {
			i.State, i.Note = blocks.Done, fmt.Sprintf("%.1f s", time.Since(began).Seconds())
			if err != nil {
				i.State, i.Note, i.Open = blocks.Failed, err.Error(), true
			}
		})
	})
}

func (a *app) build(ctx *ntconsole.Ctx, _ ntconsole.Invocation) error {
	for _, s := range steps {
		b := a.con.Feed.Add(blocks.Info{Title: s.name, State: blocks.Running})
		a.start(ctx, b, s, false)
	}
	return nil
}

func (a *app) retry(ctx *ntconsole.Ctx, _ ntconsole.Invocation) error {
	b, ok := a.con.Marked()
	if !ok {
		return errors.New("mark a step first: alt+up, up and down, then type /retry")
	}
	info := b.Info()
	i := slices.IndexFunc(steps, func(s step) bool { return s.name == info.Title })
	switch {
	case i < 0 && info.Title == "":
		return errors.New("that is not a step of the build")
	case i < 0:
		return fmt.Errorf("%s is not a step of the build", info.Title)
	case info.State == blocks.Running:
		return fmt.Errorf("%s is still running", info.Title)
	}
	b.Replace() // with nothing
	b.Update(func(i *blocks.Info) { i.State, i.Note = blocks.Running, "" })
	a.start(ctx, b, steps[i], true)
	return nil
}

func (a *app) quests(*ntconsole.Ctx, ntconsole.Invocation) error {
	b := a.con.Feed.Add(blocks.Info{Title: "quests", Note: "1 of 3", Open: true})
	b.Append(
		ntconsole.Line{{Text: "✓ ", Role: ntconsole.RoleMuted}, {Text: "light the beacon"}},
		ntconsole.Line{{Text: "… ", Role: ntconsole.RoleAccent}, {Text: "find the key to the north gate"}},
		ntconsole.Line{{Text: "✗ ", Role: ntconsole.RoleError}, {Text: "save the bridge"}},
	)
	return nil
}

func newApp() *app {
	con, _ := blocks.New(ntconsole.Options{Prompt: "> ", Slash: true})
	a := &app{con: con, tenth: time.Second / 10}
	for _, c := range []ntconsole.Command{
		{Name: "build", Usage: "build", Summary: "run the steps of a build", Run: a.build},
		{Name: "retry", Usage: "retry", Summary: "run the marked step again", Run: a.retry},
		{Name: "quests", Usage: "quests", Summary: "list the quests", Run: a.quests},
	} {
		con.Registry.Register(c)
	}
	con.Log.Add(ntconsole.KindOutput, intro)
	return a
}

func (a *app) Init() tea.Cmd { return teaconsole.Wait(a.con.Log) }

func (a *app) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		a.w, a.h = msg.Width, msg.Height
		a.con.SetSize(a.w, a.h, nil)
	case teaconsole.ChangedMsg: // something wrote to the log or to a block
		return a, teaconsole.Wait(a.con.Log)
	case tea.PasteMsg:
		a.con.Update(teaconsole.PasteFrom(msg))
	case tea.KeyPressMsg:
		if !a.con.Update(teaconsole.KeyFrom(msg)) && msg.String() == "ctrl+c" {
			return a, tea.Quit
		}
	case tea.MouseMsg:
		if ev, ok := teaconsole.MouseFrom(msg, 0, 0); ok {
			a.con.Mouse(ev, a.con.Screen(), a.w, a.h, nil)
		}
	}
	cmd, _ := teaconsole.Copy(a.con)
	return a, cmd
}

func (a *app) View() tea.View {
	v := tea.NewView(ntconsole.RenderTerm(a.con.Screen(), a.w, a.h, ntconsole.DefaultTermTheme()))
	v.AltScreen = true
	v.MouseMode = tea.MouseModeCellMotion
	return v
}

func main() {
	if _, err := tea.NewProgram(newApp()).Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
