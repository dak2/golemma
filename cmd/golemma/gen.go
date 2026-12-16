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
	"slices"
	"strconv"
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
	types := fs.String("types", "", "comma-separated Lean structures and inductive types to generate")
	funcs := fs.String("funcs", "", "comma-separated Lean functions to bind in BindFuncs")
	pkg := fs.String("pkg", os.Getenv("GOPACKAGE"), "Go package name (default: $GOPACKAGE)")
	out := fs.String("o", "", "output file (default: stdout)")
	bigNat := fs.Bool("bignat", false, "map Lean Nat to lean.Nat instead of uint64")
	bigInt := fs.Bool("bigint", false, "map Lean Int to lean.Int instead of int64")
	check := fs.Bool("check", false, "compare with the -o file instead of writing it; exit 1 if it is stale")
	if err := fs.Parse(args); err != nil {
		return exitError, nil
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(stderr, "golemma: gen takes no arguments, got %q\n", fs.Args())
		fs.Usage()
		return exitError, nil
	}
	if *types == "" && *funcs == "" || *pkg == "" {
		fmt.Fprintln(stderr, "golemma: gen needs -types or -funcs, and -pkg outside go generate")
		fs.Usage()
		return exitError, nil
	}
	if *check && *out == "" {
		fmt.Fprintln(stderr, "golemma: gen -check needs -o")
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
	code, err := gen(ctx, project, src.String(), split(*types), split(*funcs), *pkg, bigNums{*bigNat, *bigInt}, pos)
	if err != nil {
		return exitError, err
	}
	switch {
	case *check:
		old, err := os.ReadFile(*out)
		if errors.Is(err, os.ErrNotExist) {
			fmt.Fprintf(stderr, "golemma: %s is missing; run golemma gen\n", *out)
			return exitFound, nil
		}
		if err != nil {
			return exitError, err
		}
		if !bytes.Equal(old, code) {
			fmt.Fprintf(stderr, "golemma: %s is stale; rerun golemma gen\n", *out)
			return exitFound, nil
		}
		return exitOK, nil
	case *out == "":
		_, err = stdout.Write(code)
	default:
		err = os.WriteFile(*out, code, 0o644)
	}
	if err != nil {
		return exitError, err
	}
	return exitOK, nil
}

// gen describes types and funcs in src and returns their Go code. pos names
// a line and column of src for error messages.
func gen(ctx context.Context, project, src string, types, funcs []string, pkg string, big bigNums, pos func(line, col int) string) ([]byte, error) {
	w, err := leanaux.Describe(src, types, funcs)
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
	for _, m := range res.Infos() {
		if r, ok := leanaux.Report(m.Text); ok {
			var d description
			if err := json.Unmarshal([]byte(r), &d); err != nil {
				return nil, err
			}
			if len(d.Funcs) != len(funcs) {
				return nil, fmt.Errorf("golemma: gen: got %d signatures for %d functions", len(d.Funcs), len(funcs))
			}
			for i := range d.Funcs {
				// Not the name Lean resolved: a private name holds the scratch file's path.
				d.Funcs[i].Name = funcs[i]
			}
			d.Source, d.Big = src, big
			return generate(pkg, d)
		}
	}
	return nil, errors.New("golemma: gen: no result from Lean")
}

// split returns the distinct, non-empty items of the comma-separated s.
func split(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" && !slices.Contains(out, p) {
			out = append(out, p)
		}
	}
	return out
}

type leanType struct {
	Name string     `json:"name"`
	Args []leanType `json:"args"`
}

type field struct {
	Name string   `json:"name"`
	Type leanType `json:"type"`
}

type typeInfo struct {
	Name   string            `json:"name"`
	Kind   string            `json:"kind"` // "structure" or "inductive"
	Shape  string            `json:"shape"`
	Docs   map[string]string `json:"docs"` // Lean doc comments; the type's own under ""
	Fields []field           `json:"fields"`
	Ctors  []struct {
		Name  string  `json:"name"`
		Named bool    `json:"named"` // Lean writes the arguments as an object
		Args  []field `json:"args"`
	} `json:"ctors"`
}

type funcInfo struct {
	Name   string     `json:"-"` // as the user wrote it
	Doc    string     `json:"doc"`
	Params []leanType `json:"params"`
	Result leanType   `json:"result"`
}

// description is what Lean reports for gen.
type description struct {
	Types  []typeInfo `json:"types"`
	Funcs  []funcInfo `json:"funcs"`
	Source string     `json:"-"` // the Lean source BindFuncs binds against
	Big    bigNums    `json:"-"`
}

// bigNums selects the unbounded lean.Nat and lean.Int over uint64 and int64.
type bigNums struct{ Nat, Int bool }

// builtin maps leanaux.Leaves to Go types.
var builtin = map[string]string{
	"Bool": "bool", "String": "string", "Nat": "uint64", "Int": "int64", "Float": "float64",
	"Unit": "struct{}", "PUnit": "struct{}", "UInt64": "lean.UInt64", "USize": "lean.USize",
	"List": "", "Array": "", "Option": "", "Prod": "",
	// Not mapped: Lean has no ToJson instance for these.
	"Char": "", "UInt8": "", "UInt16": "", "UInt32": "", "Int8": "", "Int16": "", "Int32": "", "Int64": "",
}

type generator struct {
	goNames  map[string]string // Lean type name to Go type name
	big      bigNums
	body     bytes.Buffer
	usesLean bool
	usesJSON bool // encoding/json and fmt, for inductive types
	usesArgs bool // golemmaArgs
}

// generate writes Go types for the Lean structures and inductive types in
// d, and a Funcs struct with BindFuncs for its functions.
func generate(pkg string, d description) ([]byte, error) {
	types := d.Types
	g := &generator{goNames: map[string]string{}, big: d.Big}
	owner := map[string]string{}
	claim := func(gn, lean string) error {
		if o, ok := owner[gn]; ok {
			return fmt.Errorf("%s and %s both map to Go type %s", o, lean, gn)
		}
		owner[gn] = lean
		return nil
	}
	for _, t := range types {
		name := t.Name[strings.LastIndex(t.Name, ".")+1:]
		gn, err := goIdent(name, t.Name)
		if err != nil {
			return nil, err
		}
		if err := claim(gn, t.Name); err != nil {
			return nil, err
		}
		g.goNames[t.Name] = gn
		if t.Kind != "inductive" {
			continue
		}
		if err := claim(gn+"Variant", t.Name); err != nil {
			return nil, err
		}
		for _, c := range t.Ctors {
			cn, err := goIdent(c.Name, t.Name+"."+c.Name)
			if err != nil {
				return nil, err
			}
			if err := claim(gn+cn, t.Name+"."+c.Name); err != nil {
				return nil, err
			}
		}
	}

	if len(d.Funcs) > 0 {
		for _, gn := range []string{"Funcs", "BindFuncs"} {
			if err := claim(gn, "golemma gen"); err != nil {
				return nil, err
			}
		}
	}

	for _, t := range types {
		var err error
		if t.Kind == "inductive" {
			err = g.inductive(t)
		} else {
			err = g.structure(t)
		}
		if err != nil {
			return nil, err
		}
	}

	if len(d.Funcs) > 0 {
		if err := g.funcs(d.Funcs, d.Source); err != nil {
			return nil, err
		}
	}

	var out bytes.Buffer
	fmt.Fprintf(&out, "// Code generated by golemma gen. DO NOT EDIT.\n\npackage %s\n", pkg)
	var std, mods []string
	if len(d.Funcs) > 0 {
		std = append(std, `"context"`)
		mods = append(mods, `"github.com/dak2/golemma"`)
	}
	if g.usesJSON {
		std = append(std, `"encoding/json"`, `"fmt"`)
	}
	if g.usesLean {
		mods = append(mods, `"github.com/dak2/golemma/lean"`)
	}
	switch n := len(std) + len(mods); {
	case n == 1:
		fmt.Fprintf(&out, "\nimport %s\n", append(std, mods...)[0])
	case n > 1:
		var groups []string
		for _, imps := range [][]string{std, mods} {
			if len(imps) > 0 {
				groups = append(groups, strings.Join(imps, "\n\t"))
			}
		}
		fmt.Fprintf(&out, "\nimport (\n\t%s\n)\n", strings.Join(groups, "\n\n\t"))
	}
	out.Write(g.body.Bytes())
	if g.usesArgs {
		out.WriteString(argsHelper)
	}
	return format.Source(out.Bytes())
}

// maxParams is the most parameters golemma.Bind4 takes.
const maxParams = 4

// funcs writes a Funcs struct with a field per function, and BindFuncs,
// which binds them all against src.
func (g *generator) funcs(fns []funcInfo, src string) error {
	var fields, binds strings.Builder
	seen := map[string]string{}
	for _, f := range fns {
		fn, err := goIdent(f.Name[strings.LastIndex(f.Name, ".")+1:], f.Name)
		if err != nil {
			return err
		}
		if o, ok := seen[fn]; ok {
			return fmt.Errorf("%s and %s both map to Funcs.%s", o, f.Name, fn)
		}
		seen[fn] = f.Name
		if len(f.Params) > maxParams {
			return fmt.Errorf("%s: takes %d arguments, golemma binds at most %d", f.Name, len(f.Params), maxParams)
		}
		var ps []string
		for i, p := range f.Params {
			pt, err := g.goType(p)
			if err != nil {
				return fmt.Errorf("%s: argument %d: %w", f.Name, i+1, err)
			}
			ps = append(ps, pt)
		}
		rt, err := g.goType(f.Result)
		if err != nil {
			return fmt.Errorf("%s: result: %w", f.Name, err)
		}
		fmt.Fprintf(&fields, "\t// %s calls %s.\n%s\t%s func(%s) (%s, error)\n", fn, f.Name, docLines(f.Doc, "\t", true), fn, strings.Join(append([]string{"context.Context"}, ps...), ", "), rt)
		fmt.Fprintf(&binds, "\tif f.%s, err = golemma.Bind%d[%s](ctx, s, %q, golemmaSource); err != nil {\n\t\treturn nil, err\n\t}\n", fn, len(ps), strings.Join(append(ps, rt), ", "), f.Name)
		if len(ps) == 0 {
			continue
		}
		bn := fn + "Batch"
		if o, ok := seen[bn]; ok {
			return fmt.Errorf("%s and %s both map to Funcs.%s", o, f.Name, bn)
		}
		seen[bn] = f.Name
		sps := make([]string, len(ps))
		for i, p := range ps {
			sps[i] = "[]" + p
		}
		fmt.Fprintf(&fields, "\t// %s calls %s once per index of its slices, in one Lean command.\n\t%s func(%s) ([]%s, error)\n", bn, f.Name, bn, strings.Join(append([]string{"context.Context"}, sps...), ", "), rt)
		fmt.Fprintf(&binds, "\tif f.%s, err = golemma.BindBatch%d[%s](ctx, s, %q, golemmaSource); err != nil {\n\t\treturn nil, err\n\t}\n", bn, len(ps), strings.Join(append(ps, rt), ", "), f.Name)
	}
	b := &g.body
	fmt.Fprintf(b, "\n// golemmaSource is the Lean source the functions of Funcs are bound against.\nconst golemmaSource = %s\n", goString(src))
	fmt.Fprintf(b, "\n// Funcs calls Lean functions with Go types. BindFuncs fills it.\ntype Funcs struct {\n%s}\n", fields.String())
	fmt.Fprintf(b, "\n// BindFuncs binds the functions of Funcs on s. It returns a\n// *golemma.SchemaMismatchError if a Lean signature no longer matches the\n// generated Go types.\nfunc BindFuncs(ctx context.Context, s *golemma.Server) (*Funcs, error) {\n\tvar f Funcs\n\tvar err error\n%s\treturn &f, nil\n}\n", binds.String())
	return nil
}

// docLines returns the Lean doc comment doc as Go comment lines, each
// starting with indent, after an empty comment line if para is set.
func docLines(doc, indent string, para bool) string {
	lines := strings.Split(strings.TrimSpace(doc), "\n")
	if lines[0] == "" {
		return ""
	}
	// Not kept: Lean indents continuation lines, and Go doc shows indented
	// lines as code.
	cut := -1
	for _, l := range lines[1:] {
		if t := strings.TrimLeft(l, " \t"); t != "" && (cut < 0 || len(l)-len(t) < cut) {
			cut = len(l) - len(t)
		}
	}
	var b strings.Builder
	if para {
		b.WriteString(indent + "//\n")
	}
	for i, l := range lines {
		if i > 0 && cut > 0 {
			l = l[min(cut, len(l)-len(strings.TrimLeft(l, " \t"))):]
		}
		if l = strings.TrimRight(l, " \t"); l == "" {
			b.WriteString(indent + "//\n")
		} else {
			b.WriteString(indent + "// " + l + "\n")
		}
	}
	return b.String()
}

// goString returns s as a Go string literal, raw when it can be.
func goString(s string) string {
	// Not raw with ` or \r: a raw string cannot hold ` and drops \r.
	if strings.Contains(s, "`") || strings.Contains(s, "\r") {
		return strconv.Quote(s)
	}
	return "`" + s + "`"
}

func (g *generator) structure(t typeInfo) error {
	gn := g.goNames[t.Name]
	body := &g.body
	fmt.Fprintf(body, "\n// %s is the Lean structure %s.\n%stype %s struct {\n", gn, t.Name, docLines(t.Docs[""], "", true), gn)
	// Not a field named LeanType or LeanShape: it would clash with the method.
	seen := map[string]bool{"LeanType": true, "LeanShape": true}
	for _, f := range t.Fields {
		key, optional := strings.CutSuffix(f.Name, "?")
		fn, err := goIdent(key, t.Name+"."+f.Name)
		if err != nil {
			return err
		}
		if seen[fn] {
			return fmt.Errorf("%s: field %s maps to Go name %s, already used", t.Name, f.Name, fn)
		}
		seen[fn] = true
		if optional && f.Type.Name != "Option" {
			return fmt.Errorf("%s.%s: a field named x? must have an Option type", t.Name, f.Name)
		}
		ft, err := g.goType(f.Type)
		if err != nil {
			return fmt.Errorf("%s.%s: %w", t.Name, f.Name, err)
		}
		tag := key
		if optional {
			// Not null: Lean's derived ToJson omits a none field named x?.
			tag += ",omitempty"
		}
		fmt.Fprintf(body, "%s\t%s %s `json:%q`\n", docLines(t.Docs[f.Name], "\t", false), fn, ft, tag)
	}
	body.WriteString("}\n")
	g.methods(t)
	return nil
}

// inductive writes a struct wrapping the constructors of t, one struct per
// constructor, and JSON methods in the shape of Lean's derived ToJson.
func (g *generator) inductive(t typeInfo) error {
	gn := g.goNames[t.Name]
	vn, isM := gn+"Variant", "is"+gn
	g.usesJSON = true
	var names []string
	for _, c := range t.Ctors {
		cn, _ := goIdent(c.Name, "")
		names = append(names, gn+cn)
	}
	b := &g.body
	fmt.Fprintf(b, "\n// %s is the Lean inductive type %s. V holds one of its constructors: %s.\n%s", gn, t.Name, strings.Join(names, ", "), docLines(t.Docs[""], "", true))
	// Not a bare interface: encoding/json cannot decode into one, so it could
	// not sit in a slice, an Option or a Bind result.
	fmt.Fprintf(b, "type %s struct{ V %s }\n\n", gn, vn)
	fmt.Fprintf(b, "// %s is a constructor of %s.\n//\n//sumtype:decl\ntype %s interface{ %s() }\n", vn, gn, vn, isM)

	var marshal, unmarshalTag, unmarshalObj strings.Builder
	for i, c := range t.Ctors {
		cn := names[i]
		fmt.Fprintf(b, "\n// %s is the constructor %s.%s.\n%s", cn, t.Name, c.Name, docLines(t.Docs[c.Name], "", true))
		if len(c.Args) == 0 {
			fmt.Fprintf(b, "type %s struct{}\n", cn)
		} else {
			fmt.Fprintf(b, "type %s struct {\n", cn)
		}
		var fields []string
		seen := map[string]bool{}
		for j, a := range c.Args {
			fn := fmt.Sprintf("V%d", j)
			if c.Named {
				var err error
				if fn, err = goIdent(strings.TrimSuffix(a.Name, "?"), t.Name+"."+c.Name+"."+a.Name); err != nil {
					return err
				}
				if seen[fn] {
					return fmt.Errorf("%s.%s: argument %s maps to Go name %s, already used", t.Name, c.Name, a.Name, fn)
				}
				seen[fn] = true
			}
			ft, err := g.goType(a.Type)
			if err != nil {
				return fmt.Errorf("%s.%s: %w", t.Name, c.Name, err)
			}
			if c.Named {
				// Not omitempty for x?: in a constructor Lean writes none as null.
				fmt.Fprintf(b, "\t%s %s `json:%q`\n", fn, ft, a.Name)
			} else {
				fmt.Fprintf(b, "\t%s %s\n", fn, ft)
			}
			fields = append(fields, fn)
		}
		if len(c.Args) > 0 {
			b.WriteString("}\n")
		}
		fmt.Fprintf(b, "\nfunc (%s) %s() {}\n", cn, isM)

		fmt.Fprintf(&marshal, "\tcase %s:\n", cn)
		switch {
		case len(c.Args) == 0:
			fmt.Fprintf(&marshal, "\t\treturn json.Marshal(%q)\n", c.Name)
			fmt.Fprintf(&unmarshalTag, "\tcase %q:\n\t\tt.V = %s{}\n\t\treturn nil\n", c.Name, cn)
			continue
		case c.Named:
			fmt.Fprintf(&marshal, "\t\treturn json.Marshal(map[string]%s{%q: v})\n", cn, c.Name)
			fmt.Fprintf(&unmarshalObj, "\tcase %q:\n\t\tvar v %s\n\t\terr = json.Unmarshal(raw, &v)\n\t\tt.V = v\n", c.Name, cn)
		case len(c.Args) == 1:
			fmt.Fprintf(&marshal, "\t\treturn json.Marshal(map[string]any{%q: v.V0})\n", c.Name)
			fmt.Fprintf(&unmarshalObj, "\tcase %q:\n\t\tvar v %s\n\t\terr = json.Unmarshal(raw, &v.V0)\n\t\tt.V = v\n", c.Name, cn)
		default:
			var vs, ps []string
			for _, f := range fields {
				vs, ps = append(vs, "v."+f), append(ps, "&v."+f)
			}
			fmt.Fprintf(&marshal, "\t\treturn json.Marshal(map[string][]any{%q: {%s}})\n", c.Name, strings.Join(vs, ", "))
			fmt.Fprintf(&unmarshalObj, "\tcase %q:\n\t\tvar v %s\n\t\terr = golemmaArgs(raw, %s)\n\t\tt.V = v\n", c.Name, cn, strings.Join(ps, ", "))
			g.usesArgs = true
		}
	}

	g.methods(t)
	bind := "v := " // Not when every constructor is bare: v would be unused.
	if unmarshalObj.Len() == 0 {
		bind = ""
	}
	fmt.Fprintf(b, "\nfunc (t %s) MarshalJSON() ([]byte, error) {\n\tswitch %st.V.(type) {\n%s\t}\n\treturn nil, fmt.Errorf(\"%s: V holds no constructor\")\n}\n", gn, bind, marshal.String(), gn)
	// Not Lean's Repr syntax: the JSON is what crosses to Lean, and decodes back.
	fmt.Fprintf(b, "\n// String returns t as the JSON Lean's derived ToJson writes.\nfunc (t %s) String() string {\n\tb, err := t.MarshalJSON()\n\tif err != nil {\n\t\treturn fmt.Sprintf(\"%s{%%v}\", t.V)\n\t}\n\treturn string(b)\n}\n", gn, gn)
	fmt.Fprintf(b, "\nfunc (t *%s) UnmarshalJSON(b []byte) error {\n", gn)
	fmt.Fprintf(b, "\tvar tag string\n\tif json.Unmarshal(b, &tag) == nil {\n\t\tswitch tag {\n%s\t\t}\n\t\treturn fmt.Errorf(\"%s: unknown constructor %%q\", tag)\n\t}\n", unmarshalTag.String(), gn)
	if unmarshalObj.Len() == 0 {
		fmt.Fprintf(b, "\treturn fmt.Errorf(\"%s: want a constructor name, got %%s\", b)\n}\n", gn)
		return nil
	}
	fmt.Fprintf(b, "\tvar obj map[string]json.RawMessage\n\tif err := json.Unmarshal(b, &obj); err != nil {\n\t\treturn err\n\t}\n")
	fmt.Fprintf(b, "\tif len(obj) != 1 {\n\t\treturn fmt.Errorf(\"%s: want one constructor, got %%d keys\", len(obj))\n\t}\n", gn)
	fmt.Fprintf(b, "\tvar err error\n\tfor k, raw := range obj {\n\t\tswitch k {\n%s\t\tdefault:\n\t\t\treturn fmt.Errorf(\"%s: unknown constructor %%q\", k)\n\t\t}\n\t}\n\treturn err\n}\n", unmarshalObj.String(), gn)
	return nil
}

// methods writes the lean.Shaped methods of t.
func (g *generator) methods(t typeInfo) {
	gn := g.goNames[t.Name]
	fmt.Fprintf(&g.body, "\nfunc (%s) LeanType() string  { return %q }\nfunc (%s) LeanShape() string { return %q }\n", gn, t.Name, gn, t.Shape)
}

// argsHelper decodes the JSON array Lean writes for a constructor with
// several unnamed arguments.
const argsHelper = `
func golemmaArgs(raw json.RawMessage, args ...any) error {
	var a []json.RawMessage
	if err := json.Unmarshal(raw, &a); err != nil {
		return err
	}
	if len(a) != len(args) {
		return fmt.Errorf("got %d constructor arguments, want %d", len(a), len(args))
	}
	for i, p := range args {
		if err := json.Unmarshal(a[i], p); err != nil {
			return err
		}
	}
	return nil
}
`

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
	if t.Name == "Nat" && g.big.Nat || t.Name == "Int" && g.big.Int {
		g.usesLean = true
		return "lean." + t.Name, nil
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
