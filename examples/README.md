# Examples

- [door](door): a state machine specified and proved in Lean, implemented in Go, and tested against the Lean spec on random inputs.

Run them with Lean installed:

```sh
go generate ./examples/...   # regenerate door_gen.go from door.lean
go test ./examples/...
```
