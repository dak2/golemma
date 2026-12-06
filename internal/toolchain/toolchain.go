// Package toolchain locates the lean and lake executables installed by elan.
package toolchain

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// Toolchain holds the paths and version of a Lean installation.
type Toolchain struct {
	Lean    string
	Lake    string
	Version string // output of lean --version
}

// NotFoundError reports that lean was not found.
type NotFoundError struct {
	Searched []string
}

func (e *NotFoundError) Error() string {
	return "golemma: lean not found in " + strings.Join(e.Searched, ", ")
}

// Find looks for lean in PATH, then in $ELAN_HOME/bin (default ~/.elan/bin),
// and uses the lake next to it.
func Find(ctx context.Context) (Toolchain, error) {
	lean, searched := find()
	if lean == "" {
		return Toolchain{}, &NotFoundError{Searched: searched}
	}
	lake := filepath.Join(filepath.Dir(lean), "lake")
	out, err := exec.CommandContext(ctx, lean, "--version").Output()
	if err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			// Not the exit status alone: elan explains the failure, such as a
			// missing default toolchain, only on stderr.
			if msg := errorLine(ee.Stderr); msg != "" {
				return Toolchain{}, fmt.Errorf("golemma: %s --version: %w: %s", lean, err, msg)
			}
		}
		return Toolchain{}, fmt.Errorf("golemma: %s --version: %w", lean, err)
	}
	return Toolchain{Lean: lean, Lake: lake, Version: strings.TrimSpace(string(out))}, nil
}

// errorLine returns the first line of stderr that starts with "error:", or
// else its first non-empty line.
func errorLine(stderr []byte) string {
	lines := strings.Split(strings.TrimSpace(string(stderr)), "\n")
	for _, l := range lines {
		if strings.HasPrefix(l, "error:") {
			return l
		}
	}
	return lines[0]
}

func find() (string, []string) {
	searched := []string{"PATH"}
	if p, err := exec.LookPath("lean"); err == nil {
		return p, nil
	}
	dir := os.Getenv("ELAN_HOME")
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", searched
		}
		dir = filepath.Join(home, ".elan")
	}
	p := filepath.Join(dir, "bin", "lean")
	searched = append(searched, p)
	if fi, err := os.Stat(p); err == nil && !fi.IsDir() && fi.Mode()&0o111 != 0 {
		return p, nil
	}
	return "", searched
}
