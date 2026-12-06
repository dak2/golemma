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
	for _, args := range [][]string{nil, {"nope"}, {"axioms"}, {"-x"}} {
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
