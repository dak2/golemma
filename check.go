package golemma

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"

	"github.com/dak2/golemma/internal/proc"
)

// ErrCheckerUnavailable reports that lake check could not run, for example
// because bwrap or lake-manifest.json is missing or Lean is too old.
var ErrCheckerUnavailable = errors.New("golemma: lake check unavailable")

// CheckOptions configures Check.
type CheckOptions struct {
	// Project is the Lake project root. Empty means the working directory.
	Project string
	// Paranoid also runs every external checker bundled with Lean.
	Paranoid bool
}

// CheckReport is the outcome of lake check.
type CheckReport struct {
	// Success reports whether the project built, the kernel accepted it, and
	// no non-standard axiom, such as sorryAx, is used.
	Success bool
	// Output is lake check's combined stdout and stderr.
	Output string
}

// Check builds the project's default targets in a sandbox and replays them
// through the Lean kernel with lake check. It needs bwrap, so it runs on
// Linux only. A failed check is a report with Success false, not an error.
// Check applies no default timeout; lake check builds the whole project.
//
// A project without defaultTargets checks nothing and succeeds (Lean v4.36.0).
func Check(ctx context.Context, opts CheckOptions) (*CheckReport, error) {
	tc, err := findToolchain(ctx)
	if err != nil {
		return nil, err
	}
	args := []string{"check"}
	if opts.Paranoid {
		args = append(args, "--paranoid")
	}
	cmd := proc.CommandContext(ctx, tc.Lake, args...)
	cmd.Dir = opts.Project
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	runErr := cmd.Run()
	if ctxErr := ctx.Err(); ctxErr != nil {
		if errors.Is(ctxErr, context.DeadlineExceeded) {
			return nil, &TimeoutError{Op: "check", Err: ctxErr}
		}
		return nil, ctxErr
	}
	output := out.String()
	var ee *exec.ExitError
	switch {
	case runErr == nil:
		return &CheckReport{Success: true, Output: output}, nil
	case !errors.As(runErr, &ee):
		return nil, fmt.Errorf("golemma: check: %w", runErr)
	// Not a failed check: exit code 2 means lake check could not run, and older
	// Lake has no check command at all.
	case ee.ExitCode() == 2 || strings.Contains(output, "unknown command 'check'"):
		// Not lastLine: a missing bwrap is named first, then install hints follow.
		cause, _, _ := strings.Cut(strings.TrimSpace(output), "\n")
		return nil, fmt.Errorf("%w: %s", ErrCheckerUnavailable, cause)
	}
	return &CheckReport{Success: false, Output: output}, nil
}
