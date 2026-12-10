//go:build unix

package golemma

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/dak2/golemma/lean"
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

func TestLeanEvalFloat(t *testing.T) {
	s := startLean(t, Options{})
	defer s.Close()
	ctx := context.Background()
	src := "import Lean.Data.Json\n\nstructure Sample where\n  v : Float\nderiving Lean.ToJson\n"

	for term, want := range map[string]float64{
		"0.0":            0,
		"-0.0":           0,
		"0.1 + 0.2":      0.30000000000000004,
		"1.0 / 3.0":      1.0 / 3.0,
		"-2.5e300":       -2.5e300,
		"Float.ofBits 1": 5e-324,
		"2.0 ^ 80.0":     1 << 80,
	} {
		got, err := Eval[float64](ctx, s, term, src)
		if err != nil || got != want {
			t.Errorf("%s: %v, %v; want %v", term, got, err, want)
		}
	}
	type sample struct {
		V float64 `json:"v"`
	}
	got, err := Eval[sample](ctx, s, "{ v := 0.1 : Sample }", src)
	if err != nil || got.V != 0.1 {
		t.Errorf("derived: %+v, %v", got, err)
	}
	nan, err := Eval[string](ctx, s, "0.0 / 0.0", src)
	if err != nil || nan != "NaN" {
		t.Errorf("NaN: %q, %v", nan, err)
	}
}

func TestLeanEvalLeanTypes(t *testing.T) {
	s := startLean(t, Options{})
	defer s.Close()
	ctx := context.Background()

	p, err := Eval[lean.Pair[uint64, lean.Pair[string, bool]]](ctx, s, `(1, "a", true)`, "")
	if want := (lean.Pair[uint64, lean.Pair[string, bool]]{Fst: 1, Snd: lean.Pair[string, bool]{Fst: "a", Snd: true}}); err != nil || p != want {
		t.Errorf("Pair: %+v, %v", p, err)
	}
	u, err := Eval[[]lean.UInt64](ctx, s, "[(0 : UInt64) - 1, 7]", "")
	if err != nil || !reflect.DeepEqual(u, []lean.UInt64{1<<64 - 1, 7}) {
		t.Errorf("UInt64: %v, %v", u, err)
	}
	n, err := Eval[lean.Nat](ctx, s, "2 ^ 100", "")
	if err != nil || n.String() != "1267650600228229401496703205376" {
		t.Errorf("Nat: %v, %v", n, err)
	}
	i, err := Eval[lean.Int](ctx, s, "-(2 ^ 100 : Int)", "")
	if err != nil || i.String() != "-1267650600228229401496703205376" {
		t.Errorf("Int: %v, %v", i, err)
	}
}
