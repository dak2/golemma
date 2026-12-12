//go:build unix

package golemma

import (
	"context"
	"errors"
	"math/big"
	"reflect"
	"strings"
	"testing"

	"github.com/dak2/golemma/lean"
)

const bindSrc = `structure Session where
  count : Nat
  log : List String
deriving Lean.ToJson, Lean.FromJson

abbrev Score := Float

def step (s : Session) (msg : String) : Session :=
  { count := s.count + 1, log := s.log ++ [msg] }
def answer : Nat := 42
def scale (xs : List Score) (k : Score) (neg : Bool) : Array Score :=
  (xs.map fun x => if neg then -x * k else x * k).toArray
def pick (a : Option Int) (b c : Int) (d : Unit) : Int := a.getD (b - c)
def poly {α} (a : α) : α := a
def swap (p : Nat × List String) (big : Nat) (u : UInt64) : (List String × Nat) × UInt64 :=
  ((p.2, p.1 + big), u + 1)
`

type sessionV struct {
	Count uint64   `json:"count"`
	Log   []string `json:"log"`
}

func (sessionV) LeanType() string { return "Session" }

// staleSession is sessionV as golemma gen wrote it before Session changed.
type staleSession struct{ sessionV }

func (staleSession) LeanShape() string { return "0000000000000000" }

func TestLeanBind(t *testing.T) {
	s := startLean(t, Options{})
	defer s.Close()
	ctx := context.Background()

	ans, err := Bind0[uint64](ctx, s, "answer", bindSrc)
	if err != nil {
		t.Fatal(err)
	}
	if v, err := ans(ctx); err != nil || v != 42 {
		t.Errorf("answer: %v, %v", v, err)
	}

	step, err := Bind2[sessionV, string, sessionV](ctx, s, "step", bindSrc)
	if err != nil {
		t.Fatal(err)
	}
	got, err := step(ctx, sessionV{Count: 1, Log: []string{"a"}}, "ü\"\n")
	if want := (sessionV{2, []string{"a", "ü\"\n"}}); err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("step: %+v, %v", got, err)
	}

	if got, err := step(ctx, sessionV{}, "x"); err != nil || !reflect.DeepEqual(got.Log, []string{"x"}) {
		t.Errorf("nil slice: %+v, %v", got, err)
	}

	scale, err := Bind3[[]float64, float64, bool, []float64](ctx, s, "scale", bindSrc)
	if err != nil {
		t.Fatal(err)
	}
	if v, err := scale(ctx, []float64{0.1, 5e-324, 0}, 3, false); err != nil || !reflect.DeepEqual(v, []float64{0.30000000000000004, 1.5e-323, 0}) {
		t.Errorf("scale: %v, %v", v, err)
	}

	pick, err := Bind4[*int64, int64, int64, struct{}, int64](ctx, s, "pick", bindSrc)
	if err != nil {
		t.Fatal(err)
	}
	if v, err := pick(ctx, nil, 2, 5, struct{}{}); err != nil || v != -3 {
		t.Errorf("pick: %v, %v", v, err)
	}

	length, err := Bind1[string, uint64](ctx, s, "String.length", "")
	if err != nil {
		t.Fatal(err)
	}
	if v, err := length(ctx, "aü"); err != nil || v != 2 {
		t.Errorf("String.length: %v, %v", v, err)
	}
}

func TestLeanBindMismatch(t *testing.T) {
	s := startLean(t, Options{})
	defer s.Close()
	ctx := context.Background()

	var sm *SchemaMismatchError
	_, err := Bind2[sessionV, int, sessionV](ctx, s, "step", bindSrc)
	if !errors.As(err, &sm) || sm.Path != "arg 2" || sm.Lean != "String" {
		t.Errorf("arg type: %v", err)
	}
	_, err = Bind1[sessionV, sessionV](ctx, s, "step", bindSrc)
	if !errors.As(err, &sm) || sm.Path != "arguments" {
		t.Errorf("arity: %v", err)
	}
	_, err = Bind3[[]float64, float64, bool, []string](ctx, s, "scale", bindSrc)
	if !errors.As(err, &sm) || sm.Path != "result > element" || sm.Lean != "Float" {
		t.Errorf("abbrev in result: %v", err)
	}

	_, err = Bind2[staleSession, string, sessionV](ctx, s, "step", bindSrc)
	if !errors.As(err, &sm) || sm.Path != "arg 1" || !strings.Contains(sm.Reason, "regenerate") {
		t.Errorf("shape: %v", err)
	}

	var ee *EvalError
	if _, err := Bind1[int, int](ctx, s, "poly", bindSrc); !errors.As(err, &ee) || !strings.Contains(err.Error(), "non-explicit") {
		t.Errorf("implicit: %v", err)
	}
	if _, err := Bind0[int](ctx, s, "missing", bindSrc); !errors.As(err, &ee) || !strings.Contains(err.Error(), "missing") {
		t.Errorf("unknown: %v", err)
	}
	if _, err := Bind0[int](ctx, s, "a..b", bindSrc); err == nil || !strings.Contains(err.Error(), "invalid Lean name") {
		t.Errorf("invalid name: %v", err)
	}
	var se *SourceError
	if _, err := Bind0[int](ctx, s, "answer", bindSrc+"def oops : Nat := \"s\"\n"); !errors.As(err, &se) {
		t.Errorf("source: %v", err)
	}
}

func BenchmarkLeanBindCall(b *testing.B) {
	s, err := Start(context.Background(), Options{})
	if err != nil {
		b.Skip(err)
	}
	defer s.Close()
	ctx := context.Background()
	step, err := Bind2[sessionV, string, sessionV](ctx, s, "step", bindSrc)
	if err != nil {
		b.Fatal(err)
	}
	b.ResetTimer()
	for i := range b.N {
		if _, err := step(ctx, sessionV{Count: uint64(i)}, "m"); err != nil {
			b.Fatal(err)
		}
	}
}

func TestLeanBindLeanTypes(t *testing.T) {
	s := startLean(t, Options{})
	defer s.Close()
	ctx := context.Background()

	type in = lean.Pair[uint64, []string]
	type out = lean.Pair[lean.Pair[[]string, lean.Nat], lean.UInt64]
	swap, err := Bind3[in, lean.Nat, lean.UInt64, out](ctx, s, "swap", bindSrc)
	if err != nil {
		t.Fatal(err)
	}
	x, _ := new(big.Int).SetString("100000000000000000000", 10)
	n, _ := lean.NewNat(x)
	got, err := swap(ctx, in{Fst: 1}, n, 1<<64-1)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Fst.Fst) != 0 || got.Fst.Snd.String() != "100000000000000000001" || got.Snd != 0 {
		t.Errorf("swap: %+v", got)
	}

	var sm *SchemaMismatchError
	if _, err := Bind3[lean.Pair[uint64, string], lean.Nat, lean.UInt64, out](ctx, s, "swap", bindSrc); !errors.As(err, &sm) || sm.Path != "arg 1 > snd" {
		t.Errorf("mismatch: %v", err)
	}
}

func TestLeanNamesLikeLeans(t *testing.T) {
	s := startLean(t, Options{})
	defer s.Close()
	ctx := context.Background()
	// Lean.Elab.Command has Context and Scope too, and golemma's helpers use it.
	src := "def Context (n : Nat) : Nat := n + 1\ntheorem Scope : True := trivial\n"
	f, err := Bind1[uint64, uint64](ctx, s, "Context", src)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := f(ctx, 1); err != nil || got != 2 {
		t.Errorf("Context: %d, %v", got, err)
	}
	if _, err := s.Axioms(ctx, "Scope", src); err != nil {
		t.Errorf("axioms: %v", err)
	}
}
