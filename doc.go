// Copyright (c) 2026 Neomantra Corp.

// Package ntconsole is an in-game console: a prompt with history and
// completion, a registry of commands, and a scrollback log.
//
// It never touches a terminal. A host makes a [Model] with [New], registers
// commands on its Registry, passes each input event to [Model.Update] as a
// [Key], and draws [Model.Screen] with a renderer: [RenderTerm] for terminal
// text, package tinyconsole for an image, or one built on [Layout]. Package
// teaconsole does the converting for Bubble Tea.
//
//	con, _ := ntconsole.New(ntconsole.Options{Prompt: "> ", Slash: true})
//	con.Registry.Register(ntconsole.Command{
//		Name: "greet",
//		Run: func(ctx *ntconsole.Ctx, inv ntconsole.Invocation) error {
//			fmt.Fprintf(ctx.Out, "hello, %s\n", inv.Arg(0))
//			return nil
//		},
//	})
//
// A Model belongs to one goroutine, the one that handles input. Only its
// [Log], and the writers that come from it, may be used from others.
//
// The package imports only the standard library and x/ansi, and builds with
// TinyGo and for js/wasm. The guide is at
// https://nimbleterminal.github.io/ntconsole/docs/.
package ntconsole
