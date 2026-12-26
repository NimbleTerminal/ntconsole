---
title: "Development"
weight: 110
---

# Development

The repository uses [Task](https://taskfile.dev). `task --list` prints every task, and [`AGENTS.md`](https://github.com/NimbleTerminal/ntconsole/blob/main/AGENTS.md) states the rules the code keeps to.

## Checks

```sh
task ci     # formatting, vet, race tests, the js/wasm build and the TinyGo builds
task test   # the tests alone
task lint   # golangci-lint
task vuln   # known vulnerabilities in the dependencies (needs network)
```

`task ci` must pass before a change is committed. The race detector needs a C compiler. The TinyGo builds are skipped when `tinygo` is not installed. GitHub runs all of these on every push, `task ci` on Linux, macOS and Windows.

## Fuzzing and benchmarks

```sh
task fuzz-smoke                             # every fuzz target, 5 seconds each
task fuzz TARGET=FuzzModel FUZZTIME=5m      # one of them, on every CPU
task bench                                  # the benchmarks
task bench BASE=v0.1.0                      # and compared with that commit
```

The fuzz targets check what this guide promises on input nobody would type: no row is wider than the screen, no control character reaches it, and a completion can always be inserted. The [NimbleTerminal fuzzing fleet](https://fuzz.nimbleterminal.com) is for the long runs. An input that fails is saved under `testdata/fuzz`; commit it with the fix, and the tests run it from then on.

## The examples

The examples are a Go module of their own, so the library does not inherit their dependencies.

```sh
task run-hello      # the program in Getting started
task run-jobs       # output that opens and closes
task run-snake      # the game
task web:serve      # build the game for the browser and serve it at http://127.0.0.1:8018
task web:check      # check the built page, and play the game in Node
task screenshots    # redraw docs/images (needs ntrecord)
```

## This guide

The guide is a [Hugo](https://gohugo.io) site in `docs/hugo`, using the hugo-book theme as a git submodule. It needs the extended build of Hugo.

```sh
git submodule update --init   # fetch the theme, once
task docs:hugo:serve          # serve the guide while editing it
task web:site                 # the browser demo with the guide at its /docs/, as published
```

Every Go example in the guide and the README is checked against code that is compiled and run, in `examples/guide` and the example programs. A test names any that differ. When you change an example, change it in both places.
