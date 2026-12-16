package main

import (
	"fmt"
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
	for _, args := range [][]string{nil, {"-types", "S"}, {"-pkg", "p"}, {"-x"}, {"-types", "S", "-pkg", "p", "extra"}, {"-types", "S", "-pkg", "p", "-check"}} {
		if code, _, _ := runGen(args...); code != exitError {
			t.Errorf("%v: code %d", args, code)
		}
	}
}

const specLean = `structure Base where
  /-- Unique per session. -/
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
  | green

structure Proof where
  n : Nat
  h : n > 0

inductive Ty where
  | top
  /-- A named type.
    The tag tells apart equal names. -/
  | name (s : String) (tag? : Option Nat)
  | wrap : List Ty → Ty
  | union : Ty → Ty → Ty
deriving Lean.ToJson, Lean.FromJson

structure Holder where
  ty : Ty
  more : List (Option Ty)
deriving Lean.ToJson, Lean.FromJson

/-- Adds one. -/
private def bump (n : Nat) : Nat := n + 1

def grow (h : Holder) : Holder :=
  { h with ty := .union h.ty (.wrap [.top, .name "n" none]), more := some .top :: h.more }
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
	args := []string{"-src", src, "-types", "Color", "-funcs", "step,grow,bump,step", "-pkg", "main", "-o", gen}
	if code, _, stderr := runGen(args...); code != 0 {
		t.Fatalf("code %d: %s", code, stderr)
	}
	missing := []string{"-src", src, "-types", "Color", "-pkg", "main", "-o", filepath.Join(dir, "none_gen.go"), "-check"}
	if code, _, stderr := runGen(missing...); code != exitFound || !strings.Contains(stderr, "missing") {
		t.Errorf("check missing: code %d: %s", code, stderr)
	}
	if code, _, stderr := runGen(append(args, "-check")...); code != exitOK {
		t.Errorf("check fresh: code %d: %s", code, stderr)
	}
	code, err := os.ReadFile(gen)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"\t// Unique per session.\n\tID   uint64",
		"// TyName is the constructor Ty.name.\n//\n// A named type.\n// The tag tells apart equal names.\n",
		"\t// Bump calls bump.\n\t//\n\t// Adds one.\n",
	} {
		if !strings.Contains(string(code), want) {
			t.Errorf("missing %q in:\n%s", want, code)
		}
	}
	stale := strings.Replace(specLean, "| green", "| green\n  | blue", 1)
	if err := os.WriteFile(src, []byte(stale), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, _, stderr := runGen(append(args, "-check")...); code != exitFound || !strings.Contains(stderr, "stale") {
		t.Errorf("check stale: code %d: %s", code, stderr)
	}
	if err := os.WriteFile(src, []byte(specLean), 0o644); err != nil {
		t.Fatal(err)
	}

	out, err := goRun(t, dir, `package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/dak2/golemma"
)

func main() {
	ctx := context.Background()
	s, err := golemma.Start(ctx, golemma.Options{})
	if err != nil {
		panic(err)
	}
	defer s.Close()
	f, err := BindFuncs(ctx, s)
	if err != nil {
		panic(err)
	}
	next, err := f.Step(ctx, Session{ID: 7}, "hi")
	if err != nil {
		panic(err)
	}
	fmt.Println(next.ID, next.Log[0].Fst, next.Log[0].Snd, *next.Note)
	n, err := f.Bump(ctx, 1)
	if err != nil {
		panic(err)
	}
	fmt.Println(n)
	ns, err := f.BumpBatch(ctx, []uint64{1, 2})
	if err != nil || len(ns) != 2 || ns[1] != 3 {
		panic(fmt.Sprint("BumpBatch: ", ns, err))
	}

	tag := uint64(3)
	h, err := f.Grow(ctx, Holder{Ty: Ty{TyName{S: "a", Tag: &tag}}})
	if err != nil {
		panic(err)
	}
	if u, ok := h.Ty.V.(TyUnion); !ok || u.V0.V.(TyName).S != "a" {
		panic(fmt.Sprintf("%#v", h.Ty.V))
	}
	b, _ := json.Marshal(h)
	fmt.Println(string(b))
	fmt.Println(h.More, Ty{})
	if _, err := f.Grow(ctx, Holder{Ty: Ty{TyWrap{}}}); err != nil {
		panic(err)
	}
	changed := strings.Replace(golemmaSource, "| top", "| top\n  | bottom", 1)
	_, err = golemma.Bind1[Holder, Holder](ctx, s, "grow", changed)
	var sm *golemma.SchemaMismatchError
	if !errors.As(err, &sm) || sm.Lean != "Holder" || !strings.Contains(sm.Reason, "regenerate") {
		panic(fmt.Sprintf("changed Ty: %v", err))
	}
}
`)
	want := "7 0 hi hi\n2\n" + `{"ty":{"union":[{"name":{"s":"a","tag?":3}},{"wrap":["top",{"name":{"s":"n","tag?":null}}]}]},"more":["top"]}` + "\n[\"top\"] Ty{<nil>}"
	if err != nil || strings.TrimSpace(string(out)) != want {
		t.Errorf("go run: %v\n%s", err, out)
	}
}

// goRun runs mainGo as package main in dir, with the golemma module of this
// repository, and returns its combined output.
func goRun(t *testing.T, dir, mainGo string) ([]byte, error) {
	t.Helper()
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		"go.mod":  "module x\n\ngo 1.23\n\nrequire github.com/dak2/golemma v0.0.0\n\nreplace github.com/dak2/golemma => " + root + "\n",
		"main.go": mainGo,
	}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	cmd := exec.Command("go", "run", ".")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOFLAGS=-mod=mod")
	return cmd.CombinedOutput()
}

func TestLeanGenerateBigNums(t *testing.T) {
	skipWithoutLean(t)
	dir := t.TempDir()
	src := filepath.Join(dir, "Big.lean")
	lean := `structure Big where
  n : Nat
  i : Int
deriving Lean.ToJson, Lean.FromJson

def square (b : Big) : Big := { n := b.n * b.n, i := -b.i * b.i }
`
	if err := os.WriteFile(src, []byte(lean), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, _, stderr := runGen("-src", src, "-funcs", "square", "-bignat", "-bigint", "-pkg", "main", "-o", filepath.Join(dir, "big_gen.go")); code != 0 {
		t.Fatalf("code %d: %s", code, stderr)
	}
	out, err := goRun(t, dir, `package main

import (
	"context"
	"fmt"
	"math/big"

	"github.com/dak2/golemma"
	"github.com/dak2/golemma/lean"
)

func main() {
	ctx := context.Background()
	s, err := golemma.Start(ctx, golemma.Options{})
	if err != nil {
		panic(err)
	}
	defer s.Close()
	f, err := BindFuncs(ctx, s)
	if err != nil {
		panic(err)
	}
	x := new(big.Int).Lsh(big.NewInt(1), 64)
	n, _ := lean.NewNat(x)
	b, err := f.Square(ctx, Big{N: n, I: lean.NewInt(x)})
	if err != nil {
		panic(err)
	}
	fmt.Println(b.N, b.I)
}
`)
	want := "340282366920938463463374607431768211456 -340282366920938463463374607431768211456"
	if err != nil || strings.TrimSpace(string(out)) != want {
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
	for _, c := range []struct {
		src, flag, want string
	}{
		{src, "-types=Missing", "Missing"},
		{src, "-types=step", "not a structure"},
		{src, "-types=Proof", "Proof.h: golemma: unsupported type"},
		{src, "-funcs=Missing", "Missing"},
		{src, "-funcs=Base", "Base: golemma: unsupported type"},
		{bad, "-types=Session", fmt.Sprintf("Bad.lean:%d:18: Type mismatch", strings.Count(specLean, "\n")+1)},
	} {
		code, _, stderr := runGen("-src", c.src, c.flag, "-pkg", "p")
		if code != exitError || !strings.Contains(stderr, c.want) {
			t.Errorf("%s: code %d, stderr %q", c.flag, code, stderr)
		}
	}
}

func TestLeanGenerateLeanNames(t *testing.T) {
	skipWithoutLean(t)
	src := filepath.Join(t.TempDir(), "Spec.lean")
	// Lean.Elab.Command has State and Context too.
	spec := "inductive State where\n  | on\n  | off\n\ndef Context (s : State) : State := s\n"
	if err := os.WriteFile(src, []byte(spec), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, _, stderr := runGen("-src", src, "-types", "State", "-funcs", "Context", "-pkg", "p"); code != exitOK {
		t.Errorf("code %d: %s", code, stderr)
	}
}
