//go:build unix

package golemma

import (
	"context"
	"strings"
	"testing"
)

const goalsSrc = `theorem t (p q : Prop) (hp : p) (hq : q) : p ∧ q := by
  constructor
  · exact hp
  · exact hq
def f (n : Nat) : Nat := n + 1
`

func TestLeanGoals(t *testing.T) {
	s := startLean(t, Options{})
	defer s.Close()
	d := s.Document("Goals.lean")
	defer d.Close()
	ctx := context.Background()

	goals, err := d.Goals(ctx, goalsSrc, Pos{Line: 2, Column: 2})
	if err != nil {
		t.Fatal(err)
	}
	if len(goals) != 1 || !strings.Contains(goals[0].Text, "⊢ p ∧ q") || !strings.Contains(goals[0].Text, "hp : p") {
		t.Errorf("before constructor: %+v", goals)
	}

	goals, err = d.Goals(ctx, goalsSrc, Pos{Line: 4, Column: 12})
	if err != nil {
		t.Fatal(err)
	}
	if goals == nil || len(goals) != 0 {
		t.Errorf("after last tactic: %#v, want empty", goals)
	}

	goals, err = d.Goals(ctx, goalsSrc, Pos{Line: 5, Column: 26})
	if err != nil {
		t.Fatal(err)
	}
	if goals != nil {
		t.Errorf("outside tactic: %#v, want nil", goals)
	}
	if d.version != 1 {
		t.Errorf("version = %d, want 1 (same text must not be resent)", d.version)
	}
}

func TestLeanTermGoal(t *testing.T) {
	s := startLean(t, Options{})
	defer s.Close()
	d := s.Document("TermGoal.lean")
	defer d.Close()
	ctx := context.Background()

	g, err := d.TermGoal(ctx, goalsSrc, Pos{Line: 5, Column: 25})
	if err != nil {
		t.Fatal(err)
	}
	if g == nil || !strings.Contains(g.Text, "⊢ Nat") {
		t.Errorf("term goal = %+v", g)
	}
	g, err = d.TermGoal(ctx, goalsSrc, Pos{Line: 5, Column: 0})
	if err != nil {
		t.Fatal(err)
	}
	if g != nil {
		t.Errorf("outside term: %+v", g)
	}
}
