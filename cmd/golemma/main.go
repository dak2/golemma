// Command golemma checks Lean code from the command line.
//
// Usage:
//
//	golemma [-d DIR] axioms FILE [NAME]
//	golemma version
//
// axioms prints the axioms NAME depends on, or those of every declaration in
// FILE, and exits 1 if any depends on sorryAx, so it can be a CI step.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"runtime/debug"
	"slices"
	"strings"

	"github.com/dak2/golemma"
)

const usage = `usage:
  golemma [-d DIR] axioms FILE [NAME]  print axioms; exit 1 on sorryAx
  golemma version                      print golemma and Lean versions

flags:
`

const (
	exitOK    = 0
	exitFound = 1 // sorryAx found
	exitError = 2
)

func main() {
	os.Exit(run(context.Background(), os.Args[1:], os.Stdout, os.Stderr))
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
