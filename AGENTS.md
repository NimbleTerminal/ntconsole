# Working on ntconsole

`ntconsole` (`nimbleterminal.dev/ntconsole`) is an in-game console library.

## Rules

- The core package `ntconsole` imports only the standard library and `github.com/charmbracelet/x/ansi`. No bubbles, lipgloss or clipboard packages.
- Only `ntconsole/teaconsole` imports bubbletea; only `ntconsole/tinyconsole` imports tinybubbles. Imports never reach outside this module.
- The core is TinyGo-ready: `tinygo build -target wasm -o /dev/null ./internal/tinycheck` passes (TinyGo needs a main package; tinycheck imports the core). No `text/template`, no `reflect`-based encoding, only light `fmt` use.
- Wrapping and the prompt's horizontal scroll belong to renderers, never to the core.
- Every Go file starts with `// Copyright (c) 2026 Neomantra Corp.`. `CGO_ENABLED=0`; `GOOS=js GOARCH=wasm go build ./...` passes.
- Build tags for history stores: file store `!js && !tinygo`; localStorage store `js`; memory store untagged.
- Do not copy in code from outside Neomantra Corp.'s own projects.

## Verification

Run `task ci`: gofmt, `go mod tidy -diff`, vet, race tests, the js/wasm build, and the two TinyGo builds, `./internal/tinycheck` (the core) and `./internal/tinycheck/raster` (tinyconsole with Tiny5 Mono), each `tinygo build -target wasm -o /dev/null`. They are skipped when `tinygo` is not on `PATH`. The race tests run with `CGO_ENABLED=1`, so they need a C toolchain.

`tinyconsole/tiny5mono_glyphs.go` is generated: after changing `tinyconsole/fonts/Tiny5Mono.bdf` or `tinyconsole/internal/bdfgen`, run `go generate ./tinyconsole` (a test fails while it is stale).
