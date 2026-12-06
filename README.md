# golemma

Go client for the Lean 4 language server. Write logic in Lean, prove it, and call it from Go.

golemma runs `lean --server` (or `lake serve` in a Lake project) as a child process and talks JSON-RPC over stdio. No cgo, no Lean-side packages.

## Status

Under development. Available now:

- `Start` / `Close`: launch the Lean server and stop it with its descendants.

## Requirements

- Go 1.23+
- Lean 4 v4.36.0+ via [elan](https://github.com/leanprover/elan)

golemma looks for `lean` in `PATH`, then `$ELAN_HOME/bin` (default `~/.elan/bin`).

## Usage

```go
s, err := golemma.Start(ctx, golemma.Options{})
if err != nil {
	return err
}
defer s.Close()
fmt.Println(s.Toolchain().Version)
```

## Test

```sh
go test ./...   # tests that need Lean are skipped when it is not installed
```

## Docs

- [Design](docs/design.md): principles and non-goals
