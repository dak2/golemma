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

type field struct {
	Name string   `json:"name"`
	Type leanType `json:"type"`
}

type typeInfo struct {
	Name   string  `json:"name"`
	Kind   string  `json:"kind"` // "structure" or "inductive"
	Fields []field `json:"fields"`
	Ctors  []struct {
		Name  string  `json:"name"`
		Named bool    `json:"named"` // Lean writes the arguments as an object
		Args  []field `json:"args"`
	} `json:"ctors"`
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
	body     bytes.Buffer
	usesLean bool
	usesJSON bool // encoding/json and fmt, for inductive types
	usesArgs bool // golemmaArgs
}

// generate writes Go types for the Lean structures and inductive types in
// types.
func generate(pkg string, types []typeInfo) ([]byte, error) {
	g := &generator{goNames: map[string]string{}}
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

	var out bytes.Buffer
	fmt.Fprintf(&out, "// Code generated by golemma gen. DO NOT EDIT.\n\npackage %s\n", pkg)
	var imports []string
	if g.usesJSON {
		imports = append(imports, `"encoding/json"`, `"fmt"`)
	}
	if g.usesLean {
		imports = append(imports, `"github.com/dak2/golemma/lean"`)
	}
	switch len(imports) {
	case 0:
	case 1:
		fmt.Fprintf(&out, "\nimport %s\n", imports[0])
	default:
		fmt.Fprintf(&out, "\nimport (\n\t%s\n)\n", strings.Join(imports, "\n\t"))
	}
	out.Write(g.body.Bytes())
	if g.usesArgs {
		out.WriteString(argsHelper)
	}
	return format.Source(out.Bytes())
}

func (g *generator) structure(t typeInfo) error {
	gn := g.goNames[t.Name]
	body := &g.body
	fmt.Fprintf(body, "\n// %s is the Lean structure %s.\ntype %s struct {\n", gn, t.Name, gn)
	// Not a field named LeanType: it would clash with the method.
	seen := map[string]bool{"LeanType": true}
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
		fmt.Fprintf(body, "\t%s %s `json:%q`\n", fn, ft, tag)
	}
	fmt.Fprintf(body, "}\n\nfunc (%s) LeanType() string { return %q }\n", gn, t.Name)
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
	fmt.Fprintf(b, "\n// %s is the Lean inductive type %s. V holds one of its constructors: %s.\n", gn, t.Name, strings.Join(names, ", "))
	// Not a bare interface: encoding/json cannot decode into one, so it could
	// not sit in a slice, an Option or a Bind result.
	fmt.Fprintf(b, "type %s struct{ V %s }\n\n", gn, vn)
	fmt.Fprintf(b, "// %s is a constructor of %s.\n//\n//sumtype:decl\ntype %s interface{ %s() }\n", vn, gn, vn, isM)

	var marshal, unmarshalTag, unmarshalObj strings.Builder
	for i, c := range t.Ctors {
		cn := names[i]
		fmt.Fprintf(b, "\n// %s is the constructor %s.%s.\n", cn, t.Name, c.Name)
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

	fmt.Fprintf(b, "\nfunc (%s) LeanType() string { return %q }\n", gn, t.Name)
	bind := "v := " // Not when every constructor is bare: v would be unused.
	if unmarshalObj.Len() == 0 {
		bind = ""
	}
	fmt.Fprintf(b, "\nfunc (t %s) MarshalJSON() ([]byte, error) {\n\tswitch %st.V.(type) {\n%s\t}\n\treturn nil, fmt.Errorf(\"%s: V holds no constructor\")\n}\n", gn, bind, marshal.String(), gn)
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
