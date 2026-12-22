# `ntconsole` CHANGELOG

## v0.1.0 (unreleased)

- First release. An in-game console:
  a line editor with a kill ring, history with reverse search and prefix walk,
  a command registry with tab completion, a slash-command popup and argument
  help, scrollback with selection and copy, an optional rounded frame, remote
  line-in and log-out over a stream, a Bubble Tea adapter (`teaconsole`) and a
  TinyBubbles raster renderer with the Tiny5 Mono font (`tinyconsole`).
- A guide (`docs/hugo`), whose Go examples are compiled and run by the tests.
- Two examples, in a module of their own (`examples`): `hello`, the smallest
  program, and `snake`, a game with a console above it that also runs in the
  browser.
- `task ci` runs gofmt, `go mod tidy -diff`, vet and race tests for the library
  and the examples, the js/wasm build and the TinyGo builds of the core and of
  `tinyconsole`.
