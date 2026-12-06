//go:build unix

package golemma

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"testing"
)

const axiomsSrc = `theorem foo : 1 = 1 := rfl
theorem bar : 1 = 2 := sorry
noncomputable def baz : Nat := Classical.choice ⟨1⟩
example : True := sorry
structure P where
  x : Nat
namespace N
theorem q : ∀ p : Prop, p ∨ ¬p := Classical.em
end N
`

func TestLeanAxioms(t *testing.T) {
	s := startLean(t, Options{})
	defer s.Close()
	ctx := context.Background()
	for name, want := range map[string][]string{
		"foo": nil,
		"bar": {"sorryAx"},
		"baz": {"Classical.choice"},
		"N.q": {"propext", "Classical.choice", "Quot.sound"},
	} {
		got, err := s.Axioms(ctx, name, axiomsSrc)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		slices.Sort(got)
		slices.Sort(want)
		if !slices.Equal(got, want) {
			t.Errorf("%s: got %v, want %v", name, got, want)
		}
	}
	if _, err := s.Axioms(ctx, "nope", axiomsSrc); err == nil {
		t.Error("unknown name succeeded")
	}
}

func TestLeanDeclarationAxioms(t *testing.T) {
	s := startLean(t, Options{})
	defer s.Close()
	ds, err := s.DeclarationAxioms(context.Background(), axiomsSrc)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	var sorry []string
	for _, d := range ds {
		names = append(names, d.Name)
		if d.HasSorry() {
			sorry = append(sorry, d.Name)
		}
	}
	if want := []string{"foo", "bar", "baz", "example", "P", "N.q"}; !reflect.DeepEqual(names, want) {
		t.Errorf("names = %v, want %v", names, want)
	}
	if want := []string{"bar", "example"}; !reflect.DeepEqual(sorry, want) {
		t.Errorf("sorry = %v, want %v", sorry, want)
	}
	if ds[1].Pos != (Pos{Line: 2, Column: 0}) || ds[3].Pos != (Pos{Line: 4, Column: 0}) {
		t.Errorf("positions: %+v %+v", ds[1].Pos, ds[3].Pos)
	}
}

func TestLeanDeclarationAxiomsSourceError(t *testing.T) {
	s := startLean(t, Options{})
	defer s.Close()
	_, err := s.DeclarationAxioms(context.Background(), "def a : Nat := 1\ndef b : Nat := \"s\"\n")
	var se *SourceError
	if !errors.As(err, &se) {
		t.Fatalf("err = %v", err)
	}
	if len(se.Messages) != 1 || se.Messages[0].Span.Start != (Pos{Line: 2, Column: 15}) {
		t.Errorf("messages = %+v", se.Messages)
	}
}

func TestLeanAxiomsWithImports(t *testing.T) {
	s := startLean(t, Options{})
	defer s.Close()
	src := "import Lean\nopen Lean\ntheorem t : 1 = 1 := by decide\n"
	ds, err := s.DeclarationAxioms(context.Background(), src)
	if err != nil {
		t.Fatal(err)
	}
	if len(ds) != 1 || ds[0].Name != "t" || ds[0].Pos.Line != 3 {
		t.Errorf("got %+v", ds)
	}
}
