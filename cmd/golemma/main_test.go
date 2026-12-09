package main

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dak2/golemma"
)

func skipWithoutLean(t *testing.T) {
	t.Helper()
	_, err := golemma.FindToolchain(context.Background())
	var nf *golemma.ToolchainNotFoundError
	if errors.As(err, &nf) {
		t.Skip(err)
	}
}

func runCLI(args ...string) (int, string, string) {
	var out, errOut bytes.Buffer
	code := run(context.Background(), args, &out, &errOut)
	return code, out.String(), errOut.String()
}

func TestUsage(t *testing.T) {
	for _, args := range [][]string{nil, {"nope"}, {"axioms"}, {"-x"}, {"goals", "A.lean"}, {"check", "x"}, {"check", "-x"}} {
		if code, _, stderr := runCLI(args...); code != exitError || !strings.Contains(stderr, "usage:") {
			t.Errorf("%v: code %d, stderr %q", args, code, stderr)
		}
	}
}

func TestLeanAxioms(t *testing.T) {
	skipWithoutLean(t)
	file := filepath.Join(t.TempDir(), "A.lean")
	os.WriteFile(file, []byte("theorem a : 1 = 1 := rfl\ntheorem b : 1 = 2 := sorry\n"), 0o644)

	code, out, _ := runCLI("axioms", file)
	want := file + ":1:0: a: (none)\n" + file + ":2:0: b: sorryAx\n"
	if code != exitFound || out != want {
		t.Errorf("all: code %d, out %q, want %q", code, out, want)
	}
	if code, out, _ := runCLI("axioms", file, "a"); code != exitOK || out != "a: (none)\n" {
		t.Errorf("a: code %d, out %q", code, out)
	}
	if code, out, _ := runCLI("axioms", file, "b"); code != exitFound || out != "b: sorryAx\n" {
		t.Errorf("b: code %d, out %q", code, out)
	}
}

func TestLeanAxiomsSourceError(t *testing.T) {
	skipWithoutLean(t)
	file := filepath.Join(t.TempDir(), "A.lean")
	os.WriteFile(file, []byte("def x : Nat := \"s\"\n"), 0o644)
	code, _, stderr := runCLI("axioms", file)
	if code != exitError || !strings.Contains(stderr, "1:15:") {
		t.Errorf("code %d, stderr %q", code, stderr)
	}
}

func TestLeanVersion(t *testing.T) {
	skipWithoutLean(t)
	code, out, _ := runCLI("version")
	if code != exitOK || !strings.HasPrefix(out, "golemma ") || !strings.Contains(out, "Lean (version 4.") {
		t.Errorf("code %d, out %q", code, out)
	}
}

func TestParsePos(t *testing.T) {
	if p, err := parsePos("3:4"); err != nil || p != (golemma.Pos{Line: 3, Column: 4}) {
		t.Errorf("3:4: %v, %v", p, err)
	}
	for _, s := range []string{"3", "0:1", "1:-1", "a:b", ""} {
		if _, err := parsePos(s); err == nil {
			t.Errorf("%q: no error", s)
		}
	}
}

func TestDocName(t *testing.T) {
	dir := t.TempDir()
	if got := docName(dir, filepath.Join(dir, "Demo", "A.lean")); got != "Demo/A.lean" {
		t.Errorf("inside: %q", got)
	}
	if got := docName(dir, filepath.Join(filepath.Dir(dir), "B.lean")); got != "B.lean" {
		t.Errorf("outside: %q", got)
	}
}

func TestLeanGoals(t *testing.T) {
	skipWithoutLean(t)
	file := filepath.Join(t.TempDir(), "A.lean")
	if err := os.WriteFile(file, []byte("theorem t (n : Nat) : n + 0 = n := by\n  simp\ndef x : Nat := 1 + 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	if code, out, _ := runCLI("goals", file, "2:2"); code != exitOK || !strings.Contains(out, "⊢ n + 0 = n") {
		t.Errorf("tactic: code %d, out %q", code, out)
	}
	if code, out, _ := runCLI("goals", file, "2:6"); code != exitOK || out != "no goals\n" {
		t.Errorf("solved: code %d, out %q", code, out)
	}
	if code, out, _ := runCLI("goals", file, "3:15"); code != exitOK || !strings.Contains(out, "⊢ Nat") {
		t.Errorf("term: code %d, out %q", code, out)
	}
	if code, _, stderr := runCLI("goals", file, "9:0"); code != exitError || !strings.Contains(stderr, "no goal at") {
		t.Errorf("none: code %d, stderr %q", code, stderr)
	}
}

func TestLeanCheckUnavailable(t *testing.T) {
	skipWithoutLean(t)
	code, _, stderr := runCLI("-d", t.TempDir(), "check")
	if code != exitError || !strings.Contains(stderr, "lake check unavailable") {
		t.Errorf("code %d, stderr %q", code, stderr)
	}
}
