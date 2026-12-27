// Copyright (c) 2026 Neomantra Corp.

// Command tinycheck exists only so `tinygo build -target wasm` has a main
// package to compile: TinyGo cannot build a library package on its own. It
// imports the core ntconsole package and blocks and touches them, so they stay
// TinyGo-clean. It is never run or shipped.
package main

import (
	"io"
	"time"

	"nimbleterminal.dev/ntconsole"
	"nimbleterminal.dev/ntconsole/blocks"
)

func main() {
	th := ntconsole.DefaultTermTheme()
	println(ntconsole.RenderLine(ntconsole.Line{{Text: "ok", Role: ntconsole.RoleAccent}}, th))

	frame := &ntconsole.Frame{Title: "console"}
	println(ntconsole.RenderTermFramed(ntconsole.Screen{}, 20, 6, th, frame))

	e := ntconsole.NewEditor()
	e.Prompt = "> "
	e.Update(ntconsole.Key{Code: 'h', Text: "h"})
	e.Update(ntconsole.Key{Code: 'b', Mod: ntconsole.ModCtrl})
	e.Update(ntconsole.Key{Paste: true, Text: "i\n\U0001F44D\U0001F3FD"})
	line, cur := e.Line()
	println(ntconsole.RenderLine(line, th), cur, e.Value(), e.Cursor())

	h, err := ntconsole.NewHistory(10, ntconsole.NewMemoryStore())
	_ = h.Add("/load standard")
	prev, ok := h.Prev("dr")
	println(prev, ok, err == nil, len(h.Entries()))

	reg := ntconsole.NewRegistry()
	err = reg.Register(ntconsole.Command{
		Name: "load", Aliases: []string{"ld"}, Summary: "load a document",
		Run: func(ctx *ntconsole.Ctx, inv ntconsole.Invocation) error {
			_, rest := inv.KV()
			println(inv.Name, inv.Arg(0), len(rest))
			return nil
		},
	})
	args, serr := ntconsole.Split(`load "a b"`)
	println(err == nil, serr == nil, len(args))
	println(reg.Dispatch(&ntconsole.Ctx{}, "ld standard") == nil)
	println(reg.Dispatch(&ntconsole.Ctx{}, "nope") != nil)

	start, cands := reg.Complete("l", 1)
	println(start, len(cands), ntconsole.CommonPrefix(cands))
	var comp ntconsole.Completer = reg
	_, cands = comp.Complete("load ", 5)
	list := &ntconsole.List{Items: append(cands, ntconsole.Candidate{Text: "x", Note: "n"}), Height: 2}
	list.Move(1)
	list.Filter("")
	sel, found := list.Current()
	println(sel.Text, found, len(list.Lines()))

	lg := ntconsole.NewLog(5)
	lg.Add(ntconsole.KindEcho, "\x1b[31mone\x1b[0m\ntwo")
	w := lg.Writer(ntconsole.KindOutput)
	_, _ = w.Write([]byte("par"))
	_, _ = w.Write([]byte("tial\n"))
	lg.Scroll(ntconsole.Key{Code: ntconsole.KeyPgUp}, 1)
	lgl, following := lg.Lines()
	println(len(lgl), following, len(lg.Changed()))
	_, _ = w.Write([]byte("more"))
	lg.Wake()
	es := lg.Entries()
	println(len(lg.Pending()), es[0].Mark(), es[0].Kind.Role())
	lg.Clear()

	m, err := ntconsole.New(ntconsole.Options{Prompt: "> ", Slash: true, Host: "tinycheck"})
	m.OnText = func(ctx *ntconsole.Ctx, text string) { println("text", text) }
	for _, r := range "/load x" {
		m.Update(ntconsole.Key{Code: r, Text: string(r)})
	}
	m.Update(ntconsole.Key{Code: ntconsole.KeyTab})
	m.Update(ntconsole.Key{Code: ntconsole.KeyEnter})
	// The slash menu: open on "/", move, filter, complete, dismiss.
	for _, r := range "/c" {
		m.Update(ntconsole.Key{Code: r, Text: string(r)})
	}
	m.Update(ntconsole.Key{Code: ntconsole.KeyDown})
	menu := m.Screen()
	println(m.Busy(), len(menu.List), menu.ListTitle.Text(), len(ntconsole.Layout(menu, 40, 6)))
	m.Update(ntconsole.Key{Code: ntconsole.KeyTab})
	m.Update(ntconsole.Key{Code: ntconsole.KeyBackspace})
	m.Update(ntconsole.Key{Code: ntconsole.KeyBackspace})
	m.Update(ntconsole.Key{Code: ntconsole.KeyEsc})
	m.Editor.Reset()
	m.Update(ntconsole.Key{Code: 'r', Mod: ntconsole.ModCtrl})
	m.Update(ntconsole.Key{Code: ntconsole.KeyEsc})
	m.Ctx().Go(func(out io.Writer) { _, _ = io.WriteString(out, "bg\n") })
	println(m.PromptScreen().Cursor)
	screen := m.Screen()
	println(err == nil, len(screen.Log), screen.Following, screen.Cursor)
	println(ntconsole.RenderTerm(screen, 40, 8, th))
	// The mouse selection: drag over the log, then take the copy.
	m.Log.Add(ntconsole.KindOutput, "select me")
	f := &ntconsole.Frame{Title: "console"}
	m.SetSize(40, 8, f)
	m.Update(ntconsole.Key{Code: ntconsole.KeyPgUp})
	m.Update(ntconsole.Key{Code: ntconsole.KeyEnd, Mod: ntconsole.ModCtrl})
	for _, ev := range []ntconsole.Mouse{{Action: ntconsole.MousePress, X: 1, Y: 5}, {Action: ntconsole.MouseDrag, X: 30, Y: 5}, {Action: ntconsole.MouseRelease, X: 30, Y: 5}} {
		m.Mouse(ev, m.Screen(), 40, 8, f)
	}
	selText, selOK := m.Selection()
	cp, copied := m.TakeCopy()
	println(selText, selOK, cp, copied, m.HasSelection())
	m.ClearSelection()

	// A question, answered once it has been drawn and its time has passed.
	now := time.Unix(0, 0)
	asker, _ := ntconsole.New(ntconsole.Options{Prompt: "> ", Now: func() time.Time { return now }})
	asker.SetSize(40, 8, nil)
	asker.Ask(ntconsole.Question{Text: "Delete?", Body: "a.txt", Done: func(answer string) error {
		println("answered", answer)
		return nil
	}})
	text, asking := asker.Asking()
	rows, scrolls := asker.Popup()
	println(text, asking, rows, scrolls, ntconsole.RenderTerm(asker.Screen(), 40, 8, th))
	now = now.Add(time.Second)
	asker.Update(ntconsole.Key{Code: 'y', Text: "y"})

	// The same console, with blocks.
	con, err := blocks.New(ntconsole.Options{Prompt: "> "})
	con.SetSize(40, 8, f)
	b := con.Feed.Add(blocks.Info{Title: "compile", State: blocks.Running, Open: true})
	_, _ = io.WriteString(b, "one\ntwo")
	b.Append(ntconsole.Line{{Text: "three", Role: ntconsole.RoleAccent}})
	b.Update(func(i *blocks.Info) { i.State, i.Note = blocks.Done, "2 s" })
	con.Update(ntconsole.Key{Code: 't', Mod: ntconsole.ModCtrl})
	println(err == nil, len(con.Feed.Blocks()), con.IsOpen(b), con.Detail().String(), b.Info().State.String(), b.Text())
	println(ntconsole.RenderTermFramed(con.Screen(), 40, 8, th, f))
	con.Clear()
}
