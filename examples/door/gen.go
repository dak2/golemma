// Package door checks a Go state machine against its Lean specification.
//
// door.lean defines the door and proves that a locked door never opens in
// one step. door_gen.go holds the Go types and BindFuncs that golemma gen
// derives from it. Step is the Go implementation, and the tests compare it
// with Lean's step on random event sequences.
package door

//go:generate go run github.com/dak2/golemma/cmd/golemma gen -src door.lean -types State,Event -funcs step -o door_gen.go
