# `ntconsole` CHANGELOG

## v0.1.0 (unreleased)

- First release. An in-game console:
  a line editor with a kill ring, history with reverse search and prefix walk,
  a command registry with tab completion, a slash-command popup and argument
  help, scrollback with selection and copy, an optional rounded frame, remote
  line-in and log-out over a stream, a Bubble Tea adapter (`teaconsole`) and a
  TinyBubbles raster renderer with the Tiny5 Mono font (`tinyconsole`).
- `task ci` runs gofmt, `go mod tidy -diff`, vet, race tests, the js/wasm build
  and the TinyGo builds of the core and of `tinyconsole`.
