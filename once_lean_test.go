//go:build unix

package golemma

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func skipWithoutLean(t *testing.T) Toolchain {
	t.Helper()
	tc, err := findToolchain(context.Background())
	var nf *ToolchainNotFoundError
	if errors.As(err, &nf) {
		t.Skip(err)
	}
	if err != nil {
		t.Fatal(err)
	}
	return tc
}

func TestLeanElaborateOnce(t *testing.T) {
	skipWithoutLean(t)
	res, err := ElaborateOnce(context.Background(), "#eval 1 + 1\ndef y : Nat := \"s\"\n", Options{})
	if err != nil {
		t.Fatal(err)
	}
	if infos := res.Infos(); len(infos) != 1 || strings.TrimSpace(infos[0].Text) != "2" {
		t.Errorf("infos = %+v", infos)
	}
	errs := res.Errors()
	if len(errs) != 1 || errs[0].Span.Start != (Pos{Line: 2, Column: 15}) {
		t.Errorf("errors = %+v", errs)
	}
}

func TestLeanElaborateFile(t *testing.T) {
	skipWithoutLean(t)
	path := filepath.Join(t.TempDir(), "A.lean")
	writeFile(t, path, "theorem t : 1 = 1 := sorry\n")
	res, err := ElaborateFile(context.Background(), path, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if !res.Success() || len(res.Warnings()) != 1 {
		t.Errorf("messages = %+v", res.Messages)
	}
}

func TestLeanElaborateOnceProject(t *testing.T) {
	tc := skipWithoutLean(t)
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "lakefile.toml"), "name = \"demo\"\ndefaultTargets = [\"Demo\"]\n\n[[lean_lib]]\nname = \"Demo\"\n")
	writeFile(t, filepath.Join(dir, "Demo.lean"), "def Demo.x : Nat := 42\n")
	build := exec.Command(tc.Lake, "build")
	build.Dir = dir
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("lake build: %v\n%s", err, out)
	}

	res, err := ElaborateOnce(context.Background(), "import Demo\n#eval Demo.x\n", Options{Project: dir})
	if err != nil {
		t.Fatal(err)
	}
	if infos := res.Infos(); len(infos) != 1 || strings.TrimSpace(infos[0].Text) != "42" {
		t.Errorf("messages = %+v", res.Messages)
	}
}

func TestLeanElaborateOnceTimeout(t *testing.T) {
	skipWithoutLean(t)
	slow := "def spin : Nat → Nat\n  | 0 => 0\n  | n+1 => spin n\n#eval spin 1000000000\n"
	start := time.Now()
	_, err := ElaborateOnce(context.Background(), slow, Options{Timeout: 300 * time.Millisecond})
	var te *TimeoutError
	if !errors.As(err, &te) {
		t.Fatalf("err = %v", err)
	}
	if d := time.Since(start); d > 3*time.Second {
		t.Errorf("returned after %v", d)
	}
}

func TestLeanElaborateOnceCrash(t *testing.T) {
	skipWithoutLean(t)
	var src strings.Builder
	src.WriteString("def x : Nat := \"s\"\n")
	// Enough commands that some messages are flushed before the abort.
	for i := range 300 {
		fmt.Fprintf(&src, "#eval %d\n", i)
	}
	src.WriteString("partial def f : Nat → Nat\n  | n => f (n + 1) + 1\n#eval f 0\n")
	_, err := ElaborateOnce(context.Background(), src.String(), Options{})
	if err == nil || !strings.Contains(err.Error(), "deep recursion") {
		t.Fatalf("err = %v", err)
	}
}

func TestLeanElaborateOnceLakeFailure(t *testing.T) {
	skipWithoutLean(t)
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "lakefile.toml"), "name = \"demo\"\n\n[[require]]\nname = \"missing\"\npath = \"missing\"\n")
	_, err := ElaborateOnce(context.Background(), "#eval 1\n", Options{Project: dir})
	if err == nil || !strings.Contains(err.Error(), "missing") {
		t.Fatalf("err = %v", err)
	}
}

func writeFile(t *testing.T, path, s string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
}
