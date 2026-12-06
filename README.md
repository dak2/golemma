# golemma

Go client for the Lean 4 language server. Write logic in Lean, prove it, and call it from Go.

golemma runs `lean --server` (or `lake serve` in a Lake project) as a child process and talks JSON-RPC over stdio. No cgo, no Lean-side packages.

## Status

Under development.

## Requirements

- Go 1.23+
- Lean 4 v4.36.0+ via [elan](https://github.com/leanprover/elan)

## Docs

- [Design](docs/design.md): principles and non-goals
