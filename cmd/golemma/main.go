// Command golemma checks Lean code from the command line.
//
// Usage:
//
//	golemma [-d DIR] axioms FILE [NAME]
//	golemma [-d DIR] goals FILE LINE:COL
//	golemma [-d DIR] check [-paranoid]
//	golemma [-d DIR] gen [-import MODS] [-src FILE] [-types NAMES] [-funcs NAMES] [-pkg PKG] [-o FILE] [-check] [-bignat] [-bigint]
//	golemma version
//
// axioms prints the axioms NAME depends on, or those of every declaration in
// FILE, and exits 1 if any depends on sorryAx, so it can be a CI step.
//
// goals prints the tactic goals at LINE:COL (1-based line, 0-based column),
// or the expected type when the position is in a term.
//
// check runs lake check in the project and exits 1 if it fails.
//
// gen writes Go types for the Lean structures and inductive types -types
// and every type they reach, with the JSON shape of Lean's derived ToJson
// and FromJson and a LeanType method for Bind. For the functions -funcs it
// writes a Funcs struct, with a batch variant of each function that takes
// arguments, and BindFuncs, which binds them all against the
// imports and a copy of -src. Lean doc comments carry over. Run it with go
// generate:
//
//	//go:generate go run github.com/dak2/golemma/cmd/golemma -d ../lean gen -import Spec -types Spec.Session -funcs Spec.step -o spec_gen.go
//
// Lean Nat and Int become uint64 and int64; -bignat and -bigint make them the
// unbounded lean.Nat and lean.Int.
//
// With -check, gen writes nothing and exits 1 if the -o file differs from
// what it would write, so CI can catch a missed regeneration.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"
	"syscall"

	"github.com/dak2/golemma"
)

const usage = `usage:
  golemma [-d DIR] axioms FILE [NAME]   print axioms; exit 1 on sorryAx
  golemma [-d DIR] goals FILE LINE:COL  print goals (1-based line, 0-based column)
  golemma [-d DIR] check [-paranoid]    run lake check; exit 1 on failure
  golemma [-d DIR] gen -types NAMES     write Go types for Lean types
                       [-funcs NAMES] [-import MODS] [-src FILE] [-pkg PKG] [-o FILE]
                       [-check]  exit 1 if the -o file is stale
                       [-bignat] [-bigint]  map Nat, Int to lean.Nat, lean.Int
  golemma version                       print golemma and Lean versions

flags:
`

const (
	exitOK    = 0
	exitFound = 1 // sorryAx found, check failed, or gen -check found a stale file
	exitError = 2
)

func main() {
	// Not the default signal handling: Lean and lake run in their own process
	// group, so they would outlive golemma on Ctrl-C.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	code := run(ctx, os.Args[1:], os.Stdout, os.Stderr)
	stop()
	os.Exit(code)
}

func run(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("golemma", flag.ContinueOnError)
	fs.SetOutput(stderr)
	dir := fs.String("d", "", "Lake project root (default: none, plain lean)")
	fs.Usage = func() {
		fmt.Fprint(stderr, usage)
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		return exitError
	}
	if fs.NArg() == 0 {
		fs.Usage()
		return exitError
	}
	opts := golemma.Options{Project: *dir}
	var code int
	var err error
	switch cmd, rest := fs.Arg(0), fs.Args()[1:]; cmd {
	case "axioms":
		if len(rest) < 1 || len(rest) > 2 {
			fs.Usage()
			return exitError
		}
		code, err = axioms(ctx, opts, rest, stdout)
	case "goals":
		if len(rest) != 2 {
			fs.Usage()
			return exitError
		}
		code, err = goals(ctx, opts, rest[0], rest[1], stdout)
	case "check":
		cfs := flag.NewFlagSet("check", flag.ContinueOnError)
		cfs.SetOutput(stderr)
		cfs.Usage = fs.Usage
		paranoid := cfs.Bool("paranoid", false, "also run Lean's external checkers")
		if err := cfs.Parse(rest); err != nil {
			return exitError
		}
		if cfs.NArg() != 0 {
			fs.Usage()
			return exitError
		}
		code, err = check(ctx, golemma.CheckOptions{Project: *dir, Paranoid: *paranoid}, stdout)
	case "gen":
		code, err = genCmd(ctx, *dir, rest, stdout, stderr, fs.Usage)
	case "version":
		code, err = version(ctx, stdout)
	default:
		fmt.Fprintf(stderr, "golemma: unknown command %q\n", cmd)
		fs.Usage()
		return exitError
	}
	if err != nil {
		fmt.Fprintln(stderr, err)
		var se *golemma.SourceError
		if errors.As(err, &se) {
			for _, m := range se.Messages {
				fmt.Fprintf(stderr, "%d:%d: %s\n", m.Span.Start.Line, m.Span.Start.Column, m.Text)
			}
		}
		return exitError
	}
	return code
}

func axioms(ctx context.Context, opts golemma.Options, args []string, w io.Writer) (int, error) {
	src, err := os.ReadFile(args[0])
	if err != nil {
		return exitError, err
	}
	s, err := golemma.Start(ctx, opts)
	if err != nil {
		return exitError, err
	}
	defer s.Close()

	if len(args) == 2 {
		axs, err := s.Axioms(ctx, args[1], string(src))
		if err != nil {
			return exitError, err
		}
		fmt.Fprintf(w, "%s: %s\n", args[1], list(axs))
		if slices.Contains(axs, "sorryAx") {
			return exitFound, nil
		}
		return exitOK, nil
	}
	ds, err := s.DeclarationAxioms(ctx, string(src))
	if err != nil {
		return exitError, err
	}
	code := exitOK
	for _, d := range ds {
		fmt.Fprintf(w, "%s:%d:%d: %s: %s\n", args[0], d.Pos.Line, d.Pos.Column, d.Name, list(d.Axioms))
		if d.HasSorry() {
			code = exitFound
		}
	}
	return code, nil
}

func goals(ctx context.Context, opts golemma.Options, file, at string, w io.Writer) (int, error) {
	pos, err := parsePos(at)
	if err != nil {
		return exitError, err
	}
	src, err := os.ReadFile(file)
	if err != nil {
		return exitError, err
	}
	s, err := golemma.Start(ctx, opts)
	if err != nil {
		return exitError, err
	}
	defer s.Close()

	d := s.Document(docName(opts.Project, file))
	defer d.Close()
	gs, err := d.Goals(ctx, string(src), pos)
	if err != nil {
		return exitError, err
	}
	if gs == nil {
		g, err := d.TermGoal(ctx, string(src), pos)
		if err != nil {
			return exitError, err
		}
		if g == nil {
			return exitError, fmt.Errorf("golemma: no goal at %s:%s", file, at)
		}
		gs = []golemma.Goal{*g}
	}
	if len(gs) == 0 {
		fmt.Fprintln(w, "no goals")
	}
	for i, g := range gs {
		if i > 0 {
			fmt.Fprintln(w)
		}
		fmt.Fprintln(w, g.Text)
	}
	return exitOK, nil
}

func parsePos(s string) (golemma.Pos, error) {
	l, c, ok := strings.Cut(s, ":")
	line, err1 := strconv.Atoi(l)
	col, err2 := strconv.Atoi(c)
	if !ok || err1 != nil || err2 != nil || line < 1 || col < 0 {
		return golemma.Pos{}, fmt.Errorf("golemma: bad position %q, want LINE:COL", s)
	}
	return golemma.Pos{Line: line, Column: col}, nil
}

// docName names file relative to the project root, so that a project file
// elaborates as its own module.
func docName(project, file string) string {
	root, err1 := filepath.Abs(project)
	abs, err2 := filepath.Abs(file)
	if err1 == nil && err2 == nil {
		if rel, err := filepath.Rel(root, abs); err == nil && filepath.IsLocal(rel) {
			return filepath.ToSlash(rel)
		}
	}
	return filepath.Base(file)
}

func check(ctx context.Context, opts golemma.CheckOptions, w io.Writer) (int, error) {
	r, err := golemma.Check(ctx, opts)
	if err != nil {
		return exitError, err
	}
	fmt.Fprint(w, r.Output)
	if !r.Success {
		return exitFound, nil
	}
	return exitOK, nil
}

func version(ctx context.Context, w io.Writer) (int, error) {
	v := "(devel)"
	if bi, ok := debug.ReadBuildInfo(); ok && bi.Main.Version != "" {
		v = bi.Main.Version
	}
	fmt.Fprintf(w, "golemma %s\n", v)
	tc, err := golemma.FindToolchain(ctx)
	if err != nil {
		return exitError, err
	}
	fmt.Fprintln(w, tc.Version)
	return exitOK, nil
}

func list(axs []string) string {
	if len(axs) == 0 {
		return "(none)"
	}
	return strings.Join(axs, ", ")
}
