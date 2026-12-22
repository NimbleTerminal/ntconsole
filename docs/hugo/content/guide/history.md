---
title: "History"
weight: 70
---

# History

The up arrow brings back lines entered before. With something already typed, it brings back only the lines that start with it. Ctrl+R searches for text anywhere in a line.

## Keeping it

History lasts as long as the program unless you give it a store:

```go
con, err := ntconsole.New(ntconsole.Options{
	Prompt:     "> ",
	Slash:      true,
	Store:      ntconsole.NewFileStore(path, 500),
	HistoryMax: 500,
})
```

An error from `New` is only about loading the history. The console works regardless, and its log says what went wrong, so a program can ignore the error or report it.

| Store | Keeps lines in | Builds for |
| --- | --- | --- |
| `NewFileStore(path, max)` | a text file, one line each | everything but `js` and TinyGo |
| `NewLocalStore(key, max)` | the browser's `localStorage` | `js` |
| `NewMemoryStore()` | memory; the default | everything |

A program that runs both natively and in a browser picks one in each of two files with build tags, as [`store.go`](https://github.com/NimbleTerminal/ntconsole/blob/main/examples/snake/store.go) and [`store_js.go`](https://github.com/NimbleTerminal/ntconsole/blob/main/examples/snake/store_js.go) do in the example.

The file is plain text and other users of the computer may be able to read it. Do not have people type passwords into a console that keeps its history.

## Your own store

A store has two methods. Entries never contain line breaks.

```go
type Store interface {
	// Load returns the stored entries, oldest first.
	Load() ([]string, error)
	// Append persists one new entry after the existing ones.
	Append(entry string) error
}
```
