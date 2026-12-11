package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func runGen(args ...string) (int, string, string) {
	return runCLI(append([]string{"gen"}, args...)...)
}

func TestGenUsage(t *testing.T) {
	t.Setenv("GOPACKAGE", "")
	for _, args := range [][]string{nil, {"-types", "S"}, {"-pkg", "p"}, {"-x"}, {"-types", "S", "-pkg", "p", "extra"}} {
		if code, _, _ := runGen(args...); code != exitError {
			t.Errorf("%v: code %d", args, code)
		}
	}
}

const specLean = `structure Base where
  id : Nat
deriving Lean.ToJson, Lean.FromJson

structure Session extends Base where
  log : List (Nat × String)
  note? : Option String
deriving Lean.ToJson, Lean.FromJson

def step (s : Session) (msg : String) : Session :=
  { s with log := s.log ++ [(s.log.length, msg)], note? := some msg }

inductive Color where
  | red

structure Proof where
  n : Nat
  h : n > 0
`

// TestLeanGenerate generates types, then calls Lean through them from a
// separate Go program.
func TestLeanGenerate(t *testing.T) {
	skipWithoutLean(t)
	dir := t.TempDir()
	src := filepath.Join(dir, "Spec.lean")
	if err := os.WriteFile(src, []byte(specLean), 0o644); err != nil {
		t.Fatal(err)
	}
	gen := filepath.Join(dir, "spec_gen.go")
	if code, _, stderr := runGen("-src", src, "-types", "Session", "-pkg", "main", "-o", gen); code != 0 {
		t.Fatalf("code %d: %s", code, stderr)
	}

	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		"go.mod": "module x\n\ngo 1.23\n\nrequire github.com/dak2/golemma v0.0.0\n\nreplace github.com/dak2/golemma => " + root + "\n",
		"main.go": `package main

import (
	"context"
	"fmt"
	"os"

	"github.com/dak2/golemma"
)

func main() {
	ctx := context.Background()
	src, _ := os.ReadFile(os.Args[1])
	s, err := golemma.Start(ctx, golemma.Options{})
	if err != nil {
		panic(err)
	}
	defer s.Close()
	step, err := golemma.Bind2[Session, string, Session](ctx, s, "step", string(src))
	if err != nil {
		panic(err)
	}
	next, err := step(ctx, Session{ID: 7}, "hi")
	if err != nil {
		panic(err)
	}
	fmt.Println(next.ID, next.Log[0].Fst, next.Log[0].Snd, *next.Note)
}
`,
	}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	cmd := exec.Command("go", "run", ".", src)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOFLAGS=-mod=mod")
	out, err := cmd.CombinedOutput()
	if err != nil || strings.TrimSpace(string(out)) != "7 0 hi hi" {
		t.Errorf("go run: %v\n%s", err, out)
	}
}

func TestLeanGenerateErrors(t *testing.T) {
	skipWithoutLean(t)
	dir := t.TempDir()
	src, bad := filepath.Join(dir, "Spec.lean"), filepath.Join(dir, "Bad.lean")
	if err := os.WriteFile(src, []byte(specLean), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(bad, []byte(specLean+"def oops : Nat := \"s\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ src, types, want string }{
		{src, "Color", "inductive types are not supported"},
		{src, "Missing", "Missing"},
		{src, "step", "not a structure"},
		{src, "Proof", "Proof.h: golemma: unsupported type"},
		{bad, "Session", "Bad.lean:19:18: Type mismatch"},
	} {
		code, _, stderr := runGen("-src", c.src, "-types", c.types, "-pkg", "p")
		if code != exitError || !strings.Contains(stderr, c.want) {
			t.Errorf("%s: code %d, stderr %q", c.types, code, stderr)
		}
	}
}
