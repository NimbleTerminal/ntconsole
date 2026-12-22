// Copyright (c) 2026 Neomantra Corp.

//go:build !js

package main

import (
	"os"
	"path/filepath"

	"nimbleterminal.dev/ntconsole"
)

// historyStore keeps the lines you enter in a file in the user's cache.
func historyStore() ntconsole.Store {
	dir, err := os.UserCacheDir()
	if err != nil {
		return ntconsole.NewMemoryStore()
	}
	return ntconsole.NewFileStore(filepath.Join(dir, "ntconsole-snake", "history"), 200)
}
