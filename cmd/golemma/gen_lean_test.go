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
  | green

structure Proof where
  n : Nat
  h : n > 0

inductive Ty where
  | top
  | name (s : String) (tag? : Option Nat)
  | wrap : List Ty → Ty
  | union : Ty → Ty → Ty
deriving Lean.ToJson, Lean.FromJson

structure Holder where
  ty : Ty
  more : List (Option Ty)
deriving Lean.ToJson, Lean.FromJson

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
	if code, _, stderr := runGen("-src", src, "-types", "Session,Holder,Color", "-pkg", "main", "-o", gen); code != 0 {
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
	"encoding/json"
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

	grow, err := golemma.Bind1[Holder, Holder](ctx, s, "grow", string(src))
	if err != nil {
		panic(err)
	}
	tag := uint64(3)
	h, err := grow(ctx, Holder{Ty: Ty{TyName{S: "a", Tag: &tag}}})
	if err != nil {
		panic(err)
	}
	if u, ok := h.Ty.V.(TyUnion); !ok || u.V0.V.(TyName).S != "a" {
		panic(fmt.Sprintf("%#v", h.Ty.V))
	}
	b, _ := json.Marshal(h)
	fmt.Println(string(b))
	if _, err := grow(ctx, Holder{Ty: Ty{TyWrap{}}}); err != nil {
		panic(err)
	}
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
	want := "7 0 hi hi\n" + `{"ty":{"union":[{"name":{"s":"a","tag?":3}},{"wrap":["top",{"name":{"s":"n","tag?":null}}]}]},"more":["top"]}`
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
	for _, c := range []struct{ src, types, want string }{
		{src, "Missing", "Missing"},
		{src, "step", "not a structure"},
		{src, "Proof", "Proof.h: golemma: unsupported type"},
		{bad, "Session", fmt.Sprintf("Bad.lean:%d:18: Type mismatch", strings.Count(specLean, "\n")+1)},
	} {
		code, _, stderr := runGen("-src", c.src, "-types", c.types, "-pkg", "p")
		if code != exitError || !strings.Contains(stderr, c.want) {
			t.Errorf("%s: code %d, stderr %q", c.types, code, stderr)
		}
	}
}
