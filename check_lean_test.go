//go:build unix

package golemma

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// leanProject writes a Lake project with one library module Demo.
func leanProject(t *testing.T, demo string) string {
	t.Helper()
	dir := t.TempDir()
	lakefile := "name = \"demo\"\ndefaultTargets = [\"Demo\"]\n\n[[lean_lib]]\nname = \"Demo\"\n"
	writeFile(t, filepath.Join(dir, "lakefile.toml"), lakefile)
	writeFile(t, filepath.Join(dir, "Demo.lean"), demo)
	return dir
}

func lakeBuild(t *testing.T, tc Toolchain, dir string) {
	t.Helper()
	build := exec.Command(tc.Lake, "build")
	build.Dir = dir
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("lake build: %v\n%s", err, out)
	}
}

func TestLeanCheck(t *testing.T) {
	// Not run by default: lake check replays all of Lean's library, which
	// takes minutes.
	if os.Getenv("GOLEMMA_TEST_LAKE_CHECK") == "" {
		t.Skip("set GOLEMMA_TEST_LAKE_CHECK=1 to run")
	}
	tc := skipWithoutLean(t)
	ok := leanProject(t, "theorem Demo.t : ∀ p : Prop, p ∨ ¬p := Classical.em\n")
	lakeBuild(t, tc, ok)
	rep, err := Check(context.Background(), CheckOptions{Project: ok})
	if errors.Is(err, ErrCheckerUnavailable) {
		t.Skip(err)
	}
	if err != nil {
		t.Fatal(err)
	}
	if !rep.Success || !strings.Contains(rep.Output, "Classical.choice") {
		t.Errorf("clean project: %+v", rep)
	}

	bad := leanProject(t, "theorem Demo.t : 1 = 2 := sorry\n")
	lakeBuild(t, tc, bad)
	rep, err = Check(context.Background(), CheckOptions{Project: bad})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Success || !strings.Contains(rep.Output, "sorryAx") {
		t.Errorf("sorry project: %+v", rep)
	}
}

func TestLeanCheckUnavailable(t *testing.T) {
	tc := skipWithoutLean(t)
	dir := leanProject(t, "def Demo.x := 1\n")
	_, err := Check(context.Background(), CheckOptions{Project: dir})
	if !errors.Is(err, ErrCheckerUnavailable) {
		t.Fatalf("without lake-manifest.json: %v", err)
	}

	lakeBuild(t, tc, dir)
	t.Setenv("COMPARATOR_BWRAP", "/nonexistent/bwrap")
	_, err = Check(context.Background(), CheckOptions{Project: dir})
	if !errors.Is(err, ErrCheckerUnavailable) || !strings.Contains(err.Error(), "/nonexistent/bwrap") {
		t.Fatalf("without bwrap: %v", err)
	}
}
