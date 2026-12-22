// Copyright (c) 2026 Neomantra Corp.

//go:build js

package main

import "nimbleterminal.dev/ntconsole"

// historyStore keeps the lines you enter in the browser's localStorage.
func historyStore() ntconsole.Store {
	return ntconsole.NewLocalStore("ntconsole-snake.history", 200)
}
