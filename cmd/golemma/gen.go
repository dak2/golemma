package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"go/format"
	"io"
	"os"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/dak2/golemma"
	"github.com/dak2/golemma/internal/leanaux"
)

// genCmd runs golemma gen with args after "gen".
func genCmd(ctx context.Context, project string, args []string, stdout, stderr io.Writer, usage func()) (int, error) {
	fs := flag.NewFlagSet("gen", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() {
		usage()
		fmt.Fprintln(stderr, "\ngen flags:")
		fs.PrintDefaults()
	}
	imports := fs.String("import", "", "comma-separated Lean modules to import")
	srcFile := fs.String("src", "", "Lean file to elaborate after the imports")
	types := fs.String("types", "", "comma-separated Lean structures to generate (required)")
	pkg := fs.String("pkg", os.Getenv("GOPACKAGE"), "Go package name (default: $GOPACKAGE)")
	out := fs.String("o", "", "output file (default: stdout)")
	if err := fs.Parse(args); err != nil {
		return exitError, nil
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(stderr, "golemma: gen takes no arguments, got %q\n", fs.Args())
		fs.Usage()
		return exitError, nil
	}
	if *types == "" || *pkg == "" {
		fmt.Fprintln(stderr, "golemma: gen needs -types, and -pkg outside go generate")
		fs.Usage()
		return exitError, nil
	}

	mods := split(*imports)
	var src strings.Builder
	for _, m := range mods {
		fmt.Fprintf(&src, "import %s\n", m)
	}
	if *srcFile != "" {
		b, err := os.ReadFile(*srcFile)
		if err != nil {
			return exitError, err
		}
		src.Write(b)
	}
	pos := func(line, col int) string {
		if l := line - len(mods); *srcFile != "" && l >= 1 {
			return fmt.Sprintf("%s:%d:%d: ", *srcFile, l, col)
		}
		return ""
	}
	code, err := gen(ctx, project, src.String(), split(*types), *pkg, pos)
	if err != nil {
		return exitError, err
	}
	if *out == "" {
		_, err = stdout.Write(code)
	} else {
		err = os.WriteFile(*out, code, 0o644)
	}
	if err != nil {
		return exitError, err
	}
	return exitOK, nil
}

// gen describes types in src and returns their Go code. pos names a line
// and column of src for error messages.
func gen(ctx context.Context, project, src string, types []string, pkg string, pos func(line, col int) string) ([]byte, error) {
	w, err := leanaux.Describe(src, types, leaves())
	if err != nil {
		return nil, err
	}
	s, err := golemma.Start(ctx, golemma.Options{Project: project})
	if err != nil {
		return nil, err
	}
	defer s.Close()
	res, err := s.Elaborate(ctx, w.Text)
	if err != nil {
		return nil, err
	}
	if errs := res.Errors(); len(errs) > 0 {
		var msgs []string
		for _, m := range errs {
			p := ""
			if line, ok := w.UserLine(m.Span.Start.Line); ok {
				p = pos(line, m.Span.Start.Column)
			}
			msgs = append(msgs, p+m.Text)
		}
		return nil, errors.New(strings.Join(msgs, "\n"))
	}
	var infos []typeInfo
	for _, m := range res.Infos() {
		if r, ok := leanaux.Report(m.Text); ok {
			if err := json.Unmarshal([]byte(r), &infos); err != nil {
				return nil, err
			}
			return generate(pkg, infos)
		}
	}
	return nil, errors.New("golemma: gen: no result from Lean")
}

func split(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

type leanType struct {
	Name string     `json:"name"`
	Args []leanType `json:"args"`
}

type typeInfo struct {
	Name   string `json:"name"`
	Kind   string `json:"kind"`
	Fields []struct {
		Name string   `json:"name"`
		Type leanType `json:"type"`
	} `json:"fields"`
}

// builtin maps Lean types with a fixed Go type. Lean does not describe them.
var builtin = map[string]string{
	"Bool": "bool", "String": "string", "Nat": "uint64", "Int": "int64", "Float": "float64",
	"Unit": "struct{}", "PUnit": "struct{}", "UInt64": "lean.UInt64", "USize": "lean.USize",
	"List": "", "Array": "", "Option": "", "Prod": "",
	// Not mapped: Lean has no ToJson instance for these.
	"Char": "", "UInt8": "", "UInt16": "", "UInt32": "", "Int8": "", "Int16": "", "Int32": "", "Int64": "",
}

func leaves() []string {
	var ls []string
	for n := range builtin {
		ls = append(ls, n)
	}
	return ls
}

type generator struct {
	goNames  map[string]string // Lean type name to Go type name
	usesLean bool
}

// generate writes Go types for the Lean structures in types.
func generate(pkg string, types []typeInfo) ([]byte, error) {
	g := &generator{goNames: map[string]string{}}
	owner := map[string]string{}
	for _, t := range types {
		if t.Kind != "structure" {
			return nil, fmt.Errorf("%s: inductive types are not supported yet", t.Name)
		}
		name := t.Name[strings.LastIndex(t.Name, ".")+1:]
		gn, err := goIdent(name, t.Name)
		if err != nil {
			return nil, err
		}
		if o, ok := owner[gn]; ok {
			return nil, fmt.Errorf("%s and %s both map to Go type %s", o, t.Name, gn)
		}
		owner[gn], g.goNames[t.Name] = t.Name, gn
	}

	var body bytes.Buffer
	for _, t := range types {
		gn := g.goNames[t.Name]
		fmt.Fprintf(&body, "\n// %s is the Lean structure %s.\ntype %s struct {\n", gn, t.Name, gn)
		// Not a field named LeanType: it would clash with the method.
		seen := map[string]bool{"LeanType": true}
		for _, f := range t.Fields {
			key, optional := strings.CutSuffix(f.Name, "?")
			fn, err := goIdent(key, t.Name+"."+f.Name)
			if err != nil {
				return nil, err
			}
			if seen[fn] {
				return nil, fmt.Errorf("%s: field %s maps to Go name %s, already used", t.Name, f.Name, fn)
			}
			seen[fn] = true
			if optional && f.Type.Name != "Option" {
				return nil, fmt.Errorf("%s.%s: a field named x? must have an Option type", t.Name, f.Name)
			}
			ft, err := g.goType(f.Type)
			if err != nil {
				return nil, fmt.Errorf("%s.%s: %w", t.Name, f.Name, err)
			}
			tag := key
			if optional {
				// Not null: Lean's derived ToJson omits a none field named x?.
				tag += ",omitempty"
			}
			fmt.Fprintf(&body, "\t%s %s `json:%q`\n", fn, ft, tag)
		}
		fmt.Fprintf(&body, "}\n\nfunc (%s) LeanType() string { return %q }\n", gn, t.Name)
	}

	var out bytes.Buffer
	fmt.Fprintf(&out, "// Code generated by golemma gen. DO NOT EDIT.\n\npackage %s\n", pkg)
	if g.usesLean {
		out.WriteString("\nimport \"github.com/dak2/golemma/lean\"\n")
	}
	out.Write(body.Bytes())
	return format.Source(out.Bytes())
}

func (g *generator) goType(t leanType) (string, error) {
	arg := func(i int) (string, error) {
		if len(t.Args) <= i {
			return "", fmt.Errorf("%s: missing type argument", t.Name)
		}
		return g.goType(t.Args[i])
	}
	switch t.Name {
	case "List", "Array":
		e, err := arg(0)
		return "[]" + e, err
	case "Option":
		if len(t.Args) == 1 && t.Args[0].Name == "Option" {
			// Not **T: none and some none both encode as null.
			return "", fmt.Errorf("nested Option is not supported")
		}
		e, err := arg(0)
		return "*" + e, err
	case "Prod":
		a, err := arg(0)
		if err != nil {
			return "", err
		}
		b, err := arg(1)
		g.usesLean = true
		return "lean.Pair[" + a + ", " + b + "]", err
	}
	if gt, ok := builtin[t.Name]; ok {
		if gt == "" {
			return "", fmt.Errorf("Lean has no ToJson instance for %s", t.Name)
		}
		if strings.HasPrefix(gt, "lean.") {
			g.usesLean = true
		}
		return gt, nil
	}
	if gt, ok := g.goNames[t.Name]; ok {
		return gt, nil
	}
	return "", fmt.Errorf("no Go type for %s", t.Name)
}

// initialisms are spelled in capitals in Go names, as Effective Go does.
var initialisms = map[string]string{"id": "ID", "url": "URL", "uri": "URI", "http": "HTTP", "json": "JSON", "api": "API"}

// goIdent turns a Lean name component such as is_open into an exported Go
// identifier such as IsOpen.
func goIdent(name, full string) (string, error) {
	var b strings.Builder
	for _, part := range strings.Split(name, "_") {
		if part == "" {
			continue
		}
		if in, ok := initialisms[part]; ok {
			b.WriteString(in)
			continue
		}
		r, n := utf8.DecodeRuneInString(part)
		b.WriteRune(unicode.ToUpper(r))
		b.WriteString(part[n:])
	}
	id := b.String()
	for i, r := range id {
		if !(unicode.IsLetter(r) || r == '_' || i > 0 && unicode.IsDigit(r)) {
			return "", fmt.Errorf("%s: no Go identifier for %q", full, name)
		}
	}
	if id == "" || !unicode.IsUpper([]rune(id)[0]) {
		return "", fmt.Errorf("%s: no exported Go identifier for %q", full, name)
	}
	return id, nil
}
