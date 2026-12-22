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
```

`task ci` must pass before a change is committed. The race detector needs a C compiler. The TinyGo builds are skipped when `tinygo` is not installed.

## The examples

The examples are a Go module of their own, so the library does not inherit their dependencies.

```sh
task run-hello      # the program in Getting started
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
