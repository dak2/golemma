package golemma

import (
	"fmt"
	"slices"
)

// Severity is the severity of a Message. Values match LSP DiagnosticSeverity.
type Severity int

const (
	SeverityError Severity = iota + 1
	SeverityWarning
	SeverityInformation
	SeverityHint
)

func (s Severity) String() string {
	switch s {
	case SeverityError:
		return "error"
	case SeverityWarning:
		return "warning"
	case SeverityInformation:
		return "information"
	case SeverityHint:
		return "hint"
	}
	return fmt.Sprintf("Severity(%d)", int(s))
}

// Pos is a position in source text. Line is 1-based; Column counts code
// points from 0, as in lean --json output.
type Pos struct{ Line, Column int }

// Span is a source range.
type Span struct{ Start, End Pos }

// Message is a diagnostic reported by Lean.
type Message struct {
	Severity Severity
	Text     string
	Span     Span
}

// Result is the outcome of elaborating a source.
type Result struct {
	Source   string
	Messages []Message // sorted by position
}

// Success reports whether there are no errors.
func (r *Result) Success() bool { return len(r.Errors()) == 0 }

// Errors returns the error messages.
func (r *Result) Errors() []Message { return r.filter(SeverityError) }

// Warnings returns the warning messages.
func (r *Result) Warnings() []Message { return r.filter(SeverityWarning) }

// Infos returns the information messages, such as #eval output.
func (r *Result) Infos() []Message { return r.filter(SeverityInformation) }

func (r *Result) filter(s Severity) []Message {
	var out []Message
	for _, m := range r.Messages {
		if m.Severity == s {
			out = append(out, m)
		}
	}
	return out
}

func sortMessages(ms []Message) {
	slices.SortStableFunc(ms, func(a, b Message) int {
		if c := a.Span.Start.Line - b.Span.Start.Line; c != 0 {
			return c
		}
		return a.Span.Start.Column - b.Span.Start.Column
	})
}
