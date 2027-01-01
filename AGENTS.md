# Working on ntconsole

`ntconsole` (`nimbleterminal.dev/ntconsole`) is an in-game console library: a prompt, commands and a log that a host program feeds keys and draws. It never reads input or writes to a terminal itself.

## Where things are

| Path | Contents |
| --- | --- |
| `model.go` | `Model`: routes keys to the parts below, runs entered lines, builds `Screen` |
| `editor.go`, `keymap.go`, `key.go` | the prompt's editor, its bindings, and `Key` |
| `question.go` | questions at the prompt: the queue, when one can be answered, and its keys |
| `history.go`, `store_*.go` | history and its stores |
| `command.go`, `invocation.go`, `complete.go` | the registry, argument splitting, completion |
| `menu.go`, `list.go` | the slash menu and argument popup, and the completion list |
| `log.go`, `scroll.go` | the scrollback, and scrolling it by the rows drawn |
| `selection.go` | mouse selection and copy requests |
| `term.go`, `frame.go`, `text.go` | `Layout`, `RenderTerm`, `Frame`, and `Role`, `Span`, `Line` |
| `internal/cells/` | text as terminal cells: splitting, wrapping, words, cleaning; shared by the core and `blocks` |
| `internal/askcheck/` | what the fuzz targets check of questions, from the keys and the rows drawn; shared by the core's and `blocks`' |
| `blocks/` | `Console`: a `Model` whose output is blocks that open and close. `feed.go` holds them, `layout.go` makes their rows, `scroll.go`, `mouse.go` and `browse.go` act on them |
| `teaconsole/` | the Bubble Tea adapter |
| `tinyconsole/` | the image renderer and its font (`fonts/`, `internal/bdfgen`) |
| `remote/` | driving a console from another process (native only), and `gate.go`, which says what that process may run (everywhere) |
| `internal/tinycheck/` | main packages that exist only for TinyGo to compile |
| `examples/` | a separate module: `hello`, `jobs`, `snake`, and `guide` (the guide's code, as tests) |
| `docs/hugo/`, `web/`, `scripts/` | the guide, the browser demo's page, and the demo's checks |

## Rules

- The core package `ntconsole` imports only the standard library and `github.com/charmbracelet/x/ansi`. No bubbles, lipgloss or clipboard packages. `internal/cells` keeps to the same rule, and `blocks` to it and the core.
- Only `ntconsole/teaconsole` imports bubbletea; only `ntconsole/tinyconsole` imports tinybubbles. Imports never reach outside this module. `examples/` is a module of its own so that it may.
- The core is TinyGo-ready: `tinygo build -target wasm -o /dev/null ./internal/tinycheck` passes (TinyGo needs a main package; tinycheck imports the core). No `text/template`, no `reflect`-based encoding, only light `fmt` use.
- Wrapping and the prompt's horizontal scroll belong to `Layout`, which the renderers share. The `Model`'s text and its `Screen` are never wrapped. The `Model` calls the layout code only to place the mouse and to scroll by rows. A `blocks.Console` is the exception: the `Log` of its `Screen` is rows already wrapped to the size given to `SetSize`, which `Layout` draws one to one.
- One goroutine owns the `Model`. Only `Log` and its writers are safe from others, and in `blocks` the `Feed` and its blocks. The log calls the feed with its own lock held, so never call a method of `Log` other than `Wake` while holding `Feed.mu`.
- Every Go file starts with `// Copyright (c) 2026 Neomantra Corp.`. `CGO_ENABLED=0`; `GOOS=js GOARCH=wasm go build ./...` passes.
- Build tags for history stores: file store `!js && !tinygo`; localStorage store `js`; memory store untagged.
- Do not copy in code from outside Neomantra Corp.'s own projects.
- Name example commands and values for a generic game, never for a particular host program.

## Verification

Run `task ci`: gofmt, `go mod tidy -diff`, vet and race tests for the library and `examples/`, each benchmark once, the js/wasm build, and the two TinyGo builds, `./internal/tinycheck` (the core) and `./internal/tinycheck/raster` (tinyconsole with Tiny5 Mono), each `tinygo build -target wasm -o /dev/null`. They are skipped when `tinygo` is not on `PATH`. The race tests run with `CGO_ENABLED=1`, so they need a C toolchain.

Run `task lint` too (golangci-lint, `.golangci.yml`). `.github/workflows/ci.yml` runs both on every push, with the library's tests on the oldest supported Go, the site build, `task vuln` and `task fuzz-smoke`. Tool versions are pinned in `Taskfile.yml`, TinyGo's in the workflow.

After changing `examples/snake`, `web/` or `scripts/`, also run `task web:build web:check`, which plays the browser build in Node.

`tinyconsole/tiny5mono_glyphs.go` is generated: after changing `tinyconsole/fonts/Tiny5Mono.bdf` or `tinyconsole/internal/bdfgen`, run `go generate ./tinyconsole` (a test fails while it is stale).

### Fuzzing

`FuzzXxx` functions live in `*fuzz_test.go` files, and `go test` runs their seeds. The fleet at fuzz.nimbleterminal.com finds them by name and fuzzes them for the long term, one process on one CPU; `task fuzz-smoke` does the same briefly, and `task fuzz TARGET=FuzzModel` fuzzes one on every CPU.

- A target checks a promise of the documentation, such as "no row is wider than the screen", not only that nothing panics.
- When one fails, write a unit test that shows the bug plainly, fix it, and commit the input from `testdata/fuzz` or add it to the seeds.
- A new kind of input or operation joins `FuzzModel`, or `FuzzConsole` for blocks, with a seed that reaches it, written with the `session` and `keys` helpers.
- After changing the layout, the log, the editor, `blocks` or the protocol, run `task fuzz-smoke`.

### Benchmarks

`task bench BASE=main` times the working tree against a commit, in turns, with today's benchmarks, and prints benchstat's comparison. Use it for a change to drawing, scrolling or the log. Timings from a busy computer mean little; allocations are exact.

## Documentation

The guide in `docs/hugo/content/guide` is the reference for users. The README introduces and links to it; do not grow a second reference there. A change in behavior updates, in the same commit:

- the guide page that describes it; `keys.md` for a key, `limits.md` for something it cannot do;
- `CHANGELOG.md`;
- the doc comments, which are the API reference.

Every ```` ```go ```` block in the README and the guide must also be in `examples/guide`, `examples/hello`, `examples/jobs` or `examples/snake`, where it is compiled; `TestSnippets` names any that are not. The README's program and the one in `getting-started.md` are `examples/hello/main.go`. Output shown on a page is compared by the tests beside its code.

`task screenshots` redraws `docs/images` with ntrecord when the console's look changes. `task web:site` builds the guide and fails on a broken `relref`; its theme is a submodule (`git submodule update --init`). The site is published by a `v*` tag, or by hand.
