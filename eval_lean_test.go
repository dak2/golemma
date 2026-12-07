//go:build unix

package golemma

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
)

func TestLeanEval(t *testing.T) {
	s := startLean(t, Options{})
	defer s.Close()
	ctx := context.Background()
	src := "structure Point where\n  x : Nat\n  label : String\nderiving Lean.ToJson\ndef origin : Point := ⟨0, \"o\"⟩\n"

	n, err := Eval[uint64](ctx, s, "2 ^ 63 + 1", src)
	if err != nil || n != 1<<63+1 {
		t.Errorf("Nat: %v, %v", n, err)
	}
	str, err := Eval[string](ctx, s, `"a" ++ "ü"`, src)
	if err != nil || str != "aü" {
		t.Errorf("String: %q, %v", str, err)
	}
	opts, err := Eval[[]*int64](ctx, s, "[some (-1 : Int), none]", src)
	if err != nil || len(opts) != 2 || *opts[0] != -1 || opts[1] != nil {
		t.Errorf("List (Option Int): %v, %v", opts, err)
	}
	traced, err := Eval[uint64](ctx, s, `(dbg_trace "t"; 7 : Nat)`, src)
	if err != nil || traced != 7 {
		t.Errorf("dbg_trace: %v, %v", traced, err)
	}
	type point struct {
		X     uint64 `json:"x"`
		Label string `json:"label"`
	}
	p, err := Eval[point](ctx, s, "{ origin with x := 3 }", src)
	if err != nil || !reflect.DeepEqual(p, point{3, "o"}) {
		t.Errorf("structure: %+v, %v", p, err)
	}
}

func TestLeanEvalErrors(t *testing.T) {
	s := startLean(t, Options{})
	defer s.Close()
	ctx := context.Background()

	var ee *EvalError
	if _, err := Eval[uint64](ctx, s, `1 + "a"`, ""); !errors.As(err, &ee) || len(ee.Messages) == 0 {
		t.Errorf("type error: %v", err)
	}
	if _, err := Eval[uint64](ctx, s, `(panic! "boom" : Nat)`, ""); !errors.As(err, &ee) || !strings.Contains(err.Error(), "boom") {
		t.Errorf("panic: %v", err)
	}
	if _, err := Eval[uint64](ctx, s, `(dbg_trace "t"; panic! "late" : Nat)`, ""); !errors.As(err, &ee) || !strings.Contains(err.Error(), "late") {
		t.Errorf("panic after output: %v", err)
	}
	if _, err := Eval[uint8](ctx, s, "300", ""); !errors.As(err, &ee) || ee.Err == nil {
		t.Errorf("decode overflow: %v", err)
	}
	var se *SourceError
	if _, err := Eval[uint64](ctx, s, "1", "def x : Nat := \"s\""); !errors.As(err, &se) {
		t.Errorf("source error: %v", err)
	}
	n, err := Eval[uint64](ctx, s, "1", "")
	if err != nil || n != 1 {
		t.Errorf("after errors: %v, %v", n, err)
	}
}
