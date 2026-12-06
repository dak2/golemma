package golemma

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/dak2/golemma/internal/proc"
)

// ElaborateOnce elaborates src with a single lean --json run, without a
// server. With Options.Project set, it runs lake env lean in that directory
// so the project's modules can be imported. Only Project and Timeout are used.
func ElaborateOnce(ctx context.Context, src string, opts Options) (*Result, error) {
	return elaborateOnce(ctx, src, "", opts)
}

// ElaborateFile is ElaborateOnce for the file at path.
func ElaborateFile(ctx context.Context, path string, opts Options) (*Result, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	return elaborateOnce(ctx, string(b), abs, opts)
}

func elaborateOnce(ctx context.Context, src, path string, opts Options) (*Result, error) {
	const op = "elaborate once"
	if opts.Timeout <= 0 {
		opts.Timeout = defaultTimeout
	}
	if _, ok := ctx.Deadline(); !ok {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, opts.Timeout)
		defer cancel()
	}
	tc, err := findToolchain(ctx)
	if err != nil {
		return nil, err
	}
	input := path
	if path == "" {
		input = "--stdin"
	}
	name, args := tc.Lean, []string{"--json", input}
	if opts.Project != "" {
		name, args = tc.Lake, append([]string{"env", tc.Lean}, args...)
	}
	cmd := proc.CommandContext(ctx, name, args...)
	cmd.Dir = opts.Project
	if path == "" {
		cmd.Stdin = strings.NewReader(src)
	}
	var stdout bytes.Buffer
	var stderr head
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	runErr := cmd.Run()
	if ctxErr := ctx.Err(); ctxErr != nil {
		if errors.Is(ctxErr, context.DeadlineExceeded) {
			return nil, &TimeoutError{Op: op, Err: ctxErr}
		}
		return nil, ctxErr
	}
	// Not any nonzero exit: lean exits 1 for error messages, but a crash
	// (e.g. abort on deep recursion) can follow messages already printed.
	var ee *exec.ExitError
	if runErr != nil && !(errors.As(runErr, &ee) && ee.ExitCode() == 1) {
		return nil, fmt.Errorf("golemma: %s: %w: %s", op, runErr, stderr.summary())
	}

	msgs, err := parseJSONMessages(stdout.Bytes())
	if err != nil {
		return nil, fmt.Errorf("golemma: %s: %w", op, err)
	}
	res := &Result{Source: src, Messages: msgs}
	if runErr != nil && res.Success() {
		// Not a Result: exit 1 without errors means lean or lake itself failed.
		return nil, fmt.Errorf("golemma: %s: %w: %s", op, runErr, stderr.summary())
	}
	sortMessages(res.Messages)
	return res, nil
}

// head keeps the first maxStderr bytes written to it.
type head struct {
	buf       []byte
	truncated bool
}

const maxStderr = 64 << 10

func (h *head) Write(p []byte) (int, error) {
	n := min(len(p), maxStderr-len(h.buf))
	h.buf = append(h.buf, p[:n]...)
	h.truncated = h.truncated || n < len(p)
	return len(p), nil
}

// summary returns the line of stderr most likely to name the failure.
func (h *head) summary() string {
	s := strings.TrimSpace(string(h.buf))
	if h.truncated {
		// Not the last line: a runaway dump such as an interpreter stack
		// trace follows the line that names the cause.
		s, _, _ = strings.Cut(s, "\n")
		return s
	}
	return lastLine(s)
}

type jsonMessage struct {
	Severity string `json:"severity"`
	Data     string `json:"data"`
	Pos      Pos    `json:"pos"`
	EndPos   *Pos   `json:"endPos"`
}

func parseJSONMessages(out []byte) ([]Message, error) {
	var msgs []Message
	sc := bufio.NewScanner(bytes.NewReader(out))
	// Not the 64 KiB default: one message can hold a large goal or #eval output.
	sc.Buffer(nil, maxMessage)
	for sc.Scan() {
		line := bytes.TrimSpace(sc.Bytes())
		if len(line) == 0 {
			continue
		}
		var m jsonMessage
		if err := json.Unmarshal(line, &m); err != nil {
			return nil, fmt.Errorf("unexpected output %q", line)
		}
		end := m.Pos
		if m.EndPos != nil {
			end = *m.EndPos
		}
		msgs = append(msgs, Message{
			Severity: parseSeverity(m.Severity),
			Text:     m.Data,
			Span:     Span{Start: m.Pos, End: end},
		})
	}
	return msgs, sc.Err()
}

const maxMessage = 64 << 20

func parseSeverity(s string) Severity {
	switch s {
	case "error":
		return SeverityError
	case "warning":
		return SeverityWarning
	case "information":
		return SeverityInformation
	}
	return SeverityHint
}
