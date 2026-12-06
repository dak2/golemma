package golemma

import (
	"context"

	"github.com/dak2/golemma/internal/positions"
)

// Goal is a goal rendered by Lean, hypotheses and target included.
type Goal struct{ Text string }

// Goals sets the document text to src and returns the tactic goals before
// the tactic at at. It returns nil when at is not inside a tactic block and
// an empty, non-nil slice when every goal is solved there.
func (d *Document) Goals(ctx context.Context, src string, at Pos) ([]Goal, error) {
	var res *struct {
		Goals []string `json:"goals"`
	}
	if err := d.request(ctx, "goals", "$/lean/plainGoal", src, at, &res); err != nil {
		return nil, err
	}
	if res == nil {
		return nil, nil
	}
	goals := make([]Goal, len(res.Goals))
	for i, g := range res.Goals {
		goals[i] = Goal{Text: g}
	}
	return goals, nil
}

// TermGoal sets the document text to src and returns the expected type of
// the term at at, or nil when at is not inside a term.
func (d *Document) TermGoal(ctx context.Context, src string, at Pos) (*Goal, error) {
	var res *struct {
		Goal string `json:"goal"`
	}
	if err := d.request(ctx, "term goal", "$/lean/plainTermGoal", src, at, &res); err != nil {
		return nil, err
	}
	if res == nil {
		return nil, nil
	}
	return &Goal{Text: res.Goal}, nil
}

// Not preceded by waitForDiagnostics: Lean waits for the elaboration the
// position needs.
func (d *Document) request(ctx context.Context, op, method, src string, at Pos, result any) error {
	return d.do(ctx, op, src, func(ctx context.Context) error {
		line, char := positions.New(src).ToLSP(at.Line, at.Column)
		params := map[string]any{
			"textDocument": map[string]any{"uri": d.uri},
			"position":     map[string]any{"line": line, "character": char},
		}
		return d.s.call(ctx, op, method, params, result)
	})
}
