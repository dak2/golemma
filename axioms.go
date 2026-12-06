package golemma

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/dak2/golemma/internal/leanaux"
)

// DeclAxioms is a declaration and the axioms it depends on.
type DeclAxioms struct {
	Name   string // "example" for an example
	Pos    Pos
	Axioms []string
}

// HasSorry reports whether the declaration depends on sorryAx.
func (d DeclAxioms) HasSorry() bool { return slices.Contains(d.Axioms, "sorryAx") }

// Axioms elaborates src in a scratch document and returns the axioms that
// the declaration name depends on, with full names.
func (s *Server) Axioms(ctx context.Context, name, src string) (axs []string, err error) {
	err = s.withScratch(ctx, "axioms", func(ctx context.Context, d *Document) error {
		axs, err = d.Axioms(ctx, name, src)
		return err
	})
	return axs, err
}

// DeclarationAxioms elaborates src in a scratch document and returns every
// declaration in it with its axioms, in source order.
func (s *Server) DeclarationAxioms(ctx context.Context, src string) (ds []DeclAxioms, err error) {
	err = s.withScratch(ctx, "declaration axioms", func(ctx context.Context, d *Document) error {
		ds, err = d.DeclarationAxioms(ctx, src)
		return err
	})
	return ds, err
}

// Axioms elaborates src and returns the axioms that the declaration name
// depends on, with full names. A source with errors returns *SourceError.
func (d *Document) Axioms(ctx context.Context, name, src string) ([]string, error) {
	const op = "axioms"
	var axs []string
	if err := d.query(ctx, op, leanaux.Axioms(src, name), src, &axs); err != nil {
		return nil, err
	}
	return axs, nil
}

// DeclarationAxioms elaborates src and returns every declaration in it with
// its axioms, in source order. An example appears, named "example", only
// when it uses sorry, because examples are not added to the environment.
// A source with errors returns *SourceError.
func (d *Document) DeclarationAxioms(ctx context.Context, src string) ([]DeclAxioms, error) {
	const op = "declaration axioms"
	var raw []struct {
		Name   string   `json:"name"`
		Line   int      `json:"line"`
		Column int      `json:"column"`
		Axioms []string `json:"axioms"`
	}
	w := leanaux.Declarations(src)
	res, err := d.queryResult(ctx, op, w, src, &raw)
	if err != nil {
		return nil, err
	}
	var ds []DeclAxioms
	for _, r := range raw {
		line, _ := w.UserLine(r.Line)
		ds = append(ds, DeclAxioms{Name: r.Name, Pos: Pos{Line: line, Column: r.Column}, Axioms: r.Axioms})
	}
	lines := strings.Split(src, "\n")
	for _, m := range res.Warnings() {
		if isSorryExample(m, lines) {
			ds = append(ds, DeclAxioms{Name: "example", Pos: m.Span.Start, Axioms: []string{"sorryAx"}})
		}
	}
	slices.SortStableFunc(ds, func(a, b DeclAxioms) int {
		if c := a.Pos.Line - b.Pos.Line; c != 0 {
			return c
		}
		return a.Pos.Column - b.Pos.Column
	})
	return ds, nil
}

func isSorryExample(m Message, lines []string) bool {
	if !strings.Contains(m.Text, "declaration uses `sorry`") {
		return false
	}
	p := m.Span.Start
	if p.Line < 1 || p.Line > len(lines) {
		return false
	}
	rs := []rune(lines[p.Line-1])
	return p.Column <= len(rs) && strings.HasPrefix(string(rs[p.Column:]), "example")
}

func (d *Document) query(ctx context.Context, op string, w leanaux.Wrapped, src string, out any) error {
	_, err := d.queryResult(ctx, op, w, src, out)
	return err
}

func (d *Document) queryResult(ctx context.Context, op string, w leanaux.Wrapped, src string, out any) (*Result, error) {
	res, err := d.elaborate(ctx, op, w.Text)
	if err != nil {
		return nil, err
	}
	user := &Result{Source: src}
	var report string
	var failures []string
	for _, m := range res.Messages {
		line, ok := w.UserLine(m.Span.Start.Line)
		if !ok {
			// Not ignored: a panic still prints a default value after it.
			if p, ok := panicText(m.Text); ok {
				failures = append(failures, p)
			} else if m.Severity == SeverityError {
				failures = append(failures, m.Text)
			}
			if r, ok := leanaux.Report(m.Text); ok && m.Severity == SeverityInformation {
				report = r
			}
			continue
		}
		endLine, _ := w.UserLine(m.Span.End.Line)
		m.Span.Start.Line, m.Span.End.Line = line, max(endLine, line)
		user.Messages = append(user.Messages, m)
	}
	if errs := user.Errors(); len(errs) > 0 {
		return nil, &SourceError{Op: op, Messages: errs}
	}
	if len(failures) > 0 {
		return nil, &EvalError{Op: op, Messages: failures}
	}
	if report == "" {
		return nil, fmt.Errorf("golemma: %s: no result from Lean", op)
	}
	dec := json.NewDecoder(strings.NewReader(report))
	dec.UseNumber()
	if err := dec.Decode(out); err != nil {
		return nil, &EvalError{Op: op, Err: err}
	}
	return user, nil
}

// panicText returns the panic in an #eval message, without the term's own
// output that may precede it in the same message.
func panicText(msg string) (string, bool) {
	if strings.HasPrefix(msg, "PANIC at ") {
		return msg, true
	}
	if i := strings.Index(msg, "\nPANIC at "); i >= 0 {
		return msg[i+1:], true
	}
	return "", false
}
