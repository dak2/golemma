package golemma

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// ErrClosed is returned when a closed Server is used.
var ErrClosed = errors.New("golemma: server closed")

// ToolchainNotFoundError reports that lean was found neither in PATH nor in
// the elan bin directory.
type ToolchainNotFoundError struct {
	Searched []string
}

func (e *ToolchainNotFoundError) Error() string {
	return "golemma: lean not found in " + strings.Join(e.Searched, ", ")
}

// TimeoutError reports that ctx expired during Op. It unwraps to the context
// error.
type TimeoutError struct {
	Op  string
	Err error
}

func (e *TimeoutError) Error() string { return fmt.Sprintf("golemma: %s: %v", e.Op, e.Err) }
func (e *TimeoutError) Unwrap() error { return e.Err }

// ServerError is an error response from the Lean server.
type ServerError struct {
	Op      string
	Code    int64
	Message string
	Data    json.RawMessage
}

func (e *ServerError) Error() string {
	return fmt.Sprintf("golemma: %s: %s (code %d)", e.Op, e.Message, e.Code)
}

// ServerCrashedError reports that the Lean server exited or its pipes broke.
type ServerCrashedError struct {
	Op      string
	Err     error  // connection error
	ExitErr error  // nil if the process exited with status 0 or is still running
	Stderr  string // last 64 KiB of stderr
}

func (e *ServerCrashedError) Error() string {
	msg := fmt.Sprintf("golemma: %s: lean server crashed: %v", e.Op, e.Err)
	if e.ExitErr != nil {
		msg += " (" + e.ExitErr.Error() + ")"
	}
	if s := lastLine(e.Stderr); s != "" {
		msg += ": " + s
	}
	return msg
}

func (e *ServerCrashedError) Unwrap() error { return e.Err }

func lastLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.LastIndexByte(s, '\n'); i >= 0 {
		s = s[i+1:]
	}
	return s
}

// SourceError reports that the given source has errors, so a query on it
// could not run. Messages are positioned in the given source.
type SourceError struct {
	Op       string
	Messages []Message
}

func (e *SourceError) Error() string {
	msg := fmt.Sprintf("golemma: %s: source has %d error(s)", e.Op, len(e.Messages))
	if len(e.Messages) > 0 {
		m := e.Messages[0]
		msg += fmt.Sprintf(": %d:%d: %s", m.Span.Start.Line, m.Span.Start.Column, firstLine(m.Text))
	}
	return msg
}

func firstLine(s string) string {
	line, _, _ := strings.Cut(s, "\n")
	return line
}

// EvalError reports that Lean could not evaluate golemma's query on a
// valid source: the term does not type-check, the name is unknown, the
// evaluation panicked, or its JSON does not decode into the Go type.
type EvalError struct {
	Op       string
	Messages []string // Lean's messages
	Err      error    // decode error
}

func (e *EvalError) Error() string {
	if e.Err != nil {
		return fmt.Sprintf("golemma: %s: %v", e.Op, e.Err)
	}
	return fmt.Sprintf("golemma: %s: %s", e.Op, firstLine(strings.Join(e.Messages, "\n")))
}

func (e *EvalError) Unwrap() error { return e.Err }
