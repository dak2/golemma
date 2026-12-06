# Design

## Principles

- **Lean first, Go-friendly.** golemma reports what Lean reports, in Lean's terms: messages, goals and axioms come from Lean unchanged. Only the interface is Go: `context.Context` on every call, typed errors for `errors.As`, and generics for typed bindings.
- **Talk LSP to Lean's own server.** golemma runs `lean --server`, or `lake serve` in a Lake project, so it gets Lean's incremental elaboration and needs no Lean-side package and no cgo.
- **Lean is not bundled.** Users install it with elan, which picks each project's `lean-toolchain`. golemma finds `lean` on `PATH`, then in elan's `bin`, and takes `lake` from the same directory.
- **Standard library only.** JSON-RPC, process management and code generation use nothing outside the Go standard library.
- **Types meet at the boundary.** Go types mirror the JSON that Lean's derived `ToJson` / `FromJson` write. Binding a Lean function checks its signature against the Go types, so a mismatch fails at bind time, not at the first call.
- **Justify Lean behavior from its source.** When golemma relies on how Lean behaves, the commit links the [lean4](https://github.com/leanprover/lean4) source lines that show it.

## Non-goals

- **Editor features.** No completion, hover or go to definition: golemma serves programs, not editors.
- **Reimplementing Lean.** Parsing, elaboration and checking stay in Lean; golemma passes text in and results out.
- **Embedding the Lean runtime.** No cgo or FFI linking of compiled Lean code.
- **Interactive proof search.** No tactic-by-tactic proof state API.
- **Managing toolchains.** Installing or switching Lean versions is elan's job.
