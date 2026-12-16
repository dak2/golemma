# golemma

[![Go Reference](https://pkg.go.dev/badge/github.com/dak2/golemma.svg)](https://pkg.go.dev/github.com/dak2/golemma)

Go client for the Lean 4 language server. Write logic in Lean, prove it, and call it from Go.

golemma runs `lean --server` (or `lake serve` in a Lake project) as a child process and talks JSON-RPC over stdio. No cgo, no Lean-side packages.

## Status

Under development. Available now:

- `Start` / `Close`: launch the Lean server and stop it with its descendants.
- `Server.Elaborate`, `Document.Elaborate`: elaborate source and get Lean's messages with positions.
- `ElaborateOnce`, `ElaborateFile`: elaborate once with `lean --json`, without a server.
- `Check`: run `lake check` to replay a project through the kernel (Linux, needs `bwrap`).
- `Axioms`, `DeclarationAxioms`: list the axioms declarations depend on, e.g. to find `sorry` in CI.
- `Eval`: evaluate a Lean term and decode it into a Go value via `Lean.ToJson`.
  `Float` values round-trip exactly (Lean's own `ToJson Float` keeps 6 digits); NaN and infinities arrive as the strings `"NaN"`, `"Infinity"`, `"-Infinity"`, and `-0.0` as `0`. This applies to instances derived in the source passed to `Eval`, not in imported modules.
- `Bind0` to `Bind4`: bind a Lean function as a typed Go function. Go and Lean types are checked at bind time. A call takes about 45 ms; `BindBatch1` to `BindBatch4` evaluate many inputs in one call.
- Package `lean`: `Pair`, `UInt64`, `USize`, and unbounded `Nat` and `Int` for Lean values the Go standard types cannot hold. They work with `Eval` and `Bind`.
- `Document.Goals`, `Document.TermGoal`: tactic goals and the expected type at a position.

## CLI

```sh
go install github.com/dak2/golemma/cmd/golemma@latest
golemma axioms Spec.lean          # axioms of every declaration; exit 1 on sorry
golemma -d . axioms Spec.lean Spec.step
golemma goals Spec.lean 12:4      # goals at line 12, column 4 (0-based)
golemma -d . check                # lake check; exit 1 on failure
golemma gen -src Spec.lean -types Session -pkg spec
golemma version
```

## Generating Go types

`golemma gen` writes Go types for Lean structures and inductive types, matching the JSON of Lean's derived `ToJson`/`FromJson`, with `LeanType()` for `Bind`. `-funcs` adds typed calls to Lean functions:

```go
//go:generate go run github.com/dak2/golemma/cmd/golemma -d ../lean gen -import Spec -types Spec.Session -funcs Spec.step -o spec_gen.go
```

```go
f, err := spec.BindFuncs(ctx, s) // *golemma.SchemaMismatchError if Lean changed
next, err := f.Step(ctx, session, event)
nexts, err := f.StepBatch(ctx, sessions, events) // many inputs in one call
```

Types reached from fields or function signatures generate too. Lean doc comments on types, fields, constructors and functions carry over to the Go code. Each generated type has `LeanShape()`, a fingerprint of its Lean definition and the types it reaches, so `Bind` rejects a type not regenerated after a Lean change. `-src FILE` elaborates a single Lean file instead of, or after, `-import`. golemma imports `Lean` for it, but the file needs its own `import Lean` for `deriving Lean.ToJson` to compile in an editor or with `lean`. `BindFuncs` binds against a copy of that file taken at generation, so it detects changes only in imported modules. `-check` writes nothing and exits 1 if the `-o` file is stale, for CI. `-bignat` and `-bigint` map Lean `Nat` and `Int` to the unbounded `lean.Nat` and `lean.Int` instead of `uint64` and `int64`.

An inductive type becomes a struct holding one constructor, so it decodes anywhere, including inside slices and as a `Bind` result:

```go
type Ty struct{ V TyVariant } // V is TyTop, TyName, ...

switch v := t.V.(type) {
case TyName:
	fmt.Println(v.S)
}
```

`TyVariant` carries `//sumtype:decl`, so [gochecksumtype](https://github.com/alecthomas/go-check-sumtype) reports a switch that misses a constructor. `Ty` prints as its JSON, such as `"top"`, so `%v` in a test failure shows the value.

[examples/door](examples/door) puts it together: a Lean spec with a proof, generated types, a Go implementation, and a test comparing the two on random inputs.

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

res, err := s.Elaborate(ctx, "theorem t : 1 + 1 = 2 := rfl")
if err != nil {
	return err
}
for _, m := range res.Messages {
	fmt.Printf("%d:%d %s: %s\n", m.Span.Start.Line, m.Span.Start.Column, m.Severity, m.Text)
}
```

`Bind0` to `Bind4` turn a Lean function into a Go function. Each call costs about 45 ms, mostly elaborating the call. `BindBatch1` to `BindBatch4` evaluate a whole slice of inputs in one call, about 0.06 ms per input for 1000 inputs:

```go
step, err := golemma.BindBatch2[Session, Event, Session](ctx, s, "step", src)
next, err := step(ctx, sessions, events) // next[i] = step sessions[i] events[i]
```

## Test

```sh
go test ./...   # tests that need Lean are skipped when it is not installed
GOLEMMA_TEST_LAKE_CHECK=1 go test -run Check .   # also run lake check (slow)
```

## Release

release-please keeps a release PR with the next version and CHANGELOG, built from Conventional Commit PR titles (`feat:`, `fix:`, `feat!:`). Merging it tags the version and publishes it to pkg.go.dev. Before v1, `feat` bumps the minor and `fix` the patch.

## Docs

- [Design](docs/design.md): principles and non-goals

## License

[MIT](LICENSE)
