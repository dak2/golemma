package golemma

import (
	"context"

	"github.com/dak2/golemma/internal/leanaux"
)

// Eval elaborates src, evaluates the Lean term in its context, and decodes
// the result into T. The term's type needs a Lean.ToJson instance, and T
// must match the JSON it writes. A source with errors returns *SourceError;
// a term that fails to type-check or evaluate returns *EvalError.
func Eval[T any](ctx context.Context, s *Server, term, src string) (T, error) {
	var v T
	err := s.withScratch(ctx, "eval", func(ctx context.Context, d *Document) error {
		return d.query(ctx, "eval", leanaux.Eval(src, term), src, &v)
	})
	if err != nil {
		var zero T
		return zero, err
	}
	return v, nil
}
