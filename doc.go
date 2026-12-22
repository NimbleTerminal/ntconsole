// Copyright (c) 2026 Neomantra Corp.

// Package ntconsole is a small, TinyGo-ready console library: key events,
// semantic text roles and spans, and (in later files) a line editor,
// scrollback, a command registry and renderers.
//
// The core imports only the standard library and x/ansi. Hosts translate
// their own input events into [Key] values and draw [Line]s with a renderer.
package ntconsole
