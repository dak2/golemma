// Package leanaux builds Lean source that wraps user code with golemma's
// helper commands, and maps positions back to the user's source.
package leanaux

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

// Marker prefixes the line a helper command reports its JSON with.
const Marker = "golemma-result:"

// Report returns the JSON of the last line of msg that starts with Marker.
func Report(msg string) (string, bool) {
	// Not only a prefix of msg: #eval puts the term's own output, such as
	// dbg_trace, in the same message before ours.
	lines := strings.Split(msg, "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		if r, ok := strings.CutPrefix(lines[i], Marker); ok {
			return r, true
		}
	}
	return "", false
}

const header = "import Lean\n"

var (
	//go:embed axioms.lean
	axiomsLean string
	//go:embed bind.lean
	bindLean string
	//go:embed call.lean
	callLean string
	//go:embed declarations.lean
	declarationsLean string
	//go:embed describe.lean
	describeLean string
	//go:embed eval.lean
	evalLean string
	//go:embed float.lean
	floatLean string
	//go:embed gen.lean
	genLean string
	//go:embed signature.lean
	signatureLean string
)

var floatLines = strings.Count(floatLean, "\n")

// Wrapped is user source with golemma's header and helpers. Its lines are:
// "import Lean", the user's header (imports), float.lean, the rest of the
// user's source, and a trailing command.
type Wrapped struct {
	Text      string
	headLines int // lines of the user's header
	bodyLines int // lines of the rest of the user's source
}

func wrap(src, cmd string) Wrapped {
	if !strings.HasSuffix(src, "\n") {
		src += "\n"
	}
	head, body := splitHeader(src)
	return Wrapped{
		Text:      header + head + floatLean + body + cmd,
		headLines: strings.Count(head, "\n"),
		bodyLines: strings.Count(body, "\n"),
	}
}

// bodyStart is the first line of the user's body in Text.
func (w Wrapped) bodyStart() int { return 1 + w.headLines + floatLines + 1 }

// Axioms wraps src with a command reporting the axioms name depends on.
func Axioms(src, name string) Wrapped {
	return wrap(src, fill(axiomsLean, "{{NAME}}", leanString(name)))
}

// Declarations wraps src with a command reporting every declaration in src
// and its axioms.
func Declarations(src string) Wrapped {
	w := wrap(src, "")
	from, to := w.bodyStart(), w.bodyStart()+w.bodyLines-1
	w.Text += fill(declarationsLean, "{{FROM}}", strconv.Itoa(from), "{{TO}}", strconv.Itoa(to))
	return w
}

// Eval wraps src with a command printing term as JSON via Lean.ToJson.
func Eval(src, term string) Wrapped {
	return wrap(src, fill(evalLean, "{{TERM}}", term))
}

// Leaves are the Lean types golemma maps to fixed Go types. Describe and
// shapes stop at them.
var Leaves = []string{
	"Bool", "String", "Nat", "Int", "Float", "Unit", "PUnit", "UInt64", "USize",
	"List", "Array", "Option", "Prod",
	"Char", "UInt8", "UInt16", "UInt32", "Int8", "Int16", "Int32", "Int64",
}

// describe returns describe.lean, the helpers Describe and Signature share.
func describe() string {
	ls := make([]string, len(Leaves))
	for i, l := range Leaves {
		ls[i] = leanString(l)
	}
	return fill(describeLean, "{{LEAVES}}", strings.Join(ls, ", "))
}

// Signature wraps src with a command reporting the parameter and result
// types of the function name, and the shapes of the types shapes in order
// (null for a type Lean cannot describe). It fails if a name is not a valid
// Lean name.
func Signature(src, name string, shapes []string) (Wrapped, error) {
	id, err := leanIdent(name)
	if err != nil {
		return Wrapped{}, err
	}
	ss, err := nameLits(shapes)
	if err != nil {
		return Wrapped{}, err
	}
	return wrap(src, bindLean+describe()+fill(signatureLean, "{{NAME}}", id, "{{SHAPES}}", ss)), nil
}

// Describe wraps src with a command reporting the types names, the
// signatures of the functions funcs in order, and the user types they reach,
// each with its shape. Leaves are not described.
func Describe(src string, names, funcs []string) (Wrapped, error) {
	ids, err := nameLits(names)
	if err != nil {
		return Wrapped{}, err
	}
	fs, err := nameLits(funcs)
	if err != nil {
		return Wrapped{}, err
	}
	return wrap(src, bindLean+describe()+fill(genLean, "{{NAMES}}", ids, "{{FUNCS}}", fs)), nil
}

// nameLits returns names as comma-separated Lean name literals.
func nameLits(names []string) (string, error) {
	ids := make([]string, len(names))
	for i, n := range names {
		id, err := leanIdent(n)
		if err != nil {
			return "", err
		}
		ids[i] = "`" + id
	}
	return strings.Join(ids, ", "), nil
}

// Call wraps src with a command applying the function name to args, each
// the JSON of an argument, and printing the result as JSON. Lean infers
// each argument's type from name's signature.
func Call(src, name string, args []string) (Wrapped, error) {
	fn, err := leanIdent(name)
	if err != nil {
		return Wrapped{}, err
	}
	return call(src, fn, args), nil
}

// CallBatch is Call for lists: args[i] is the JSON array of the i-th
// argument of every call, and the result is the JSON array of the results.
// Lean stops at the shortest list.
func CallBatch(src, name string, args []string) (Wrapped, error) {
	fn, err := leanIdent(name)
	if err != nil {
		return Wrapped{}, err
	}
	return call(src, fmt.Sprintf("GolemmaBind.map%d %s", len(args), fn), args), nil
}

func call(src, fn string, args []string) Wrapped {
	var dec, app strings.Builder
	for i, a := range args {
		fmt.Fprintf(&dec, "  let a%d ← GolemmaBind.decode _ %s\n", i, leanString(a))
		fmt.Fprintf(&app, " a%d", i)
	}
	return wrap(src, bindLean+fill(callLean, "{{DECODE}}", dec.String(), "{{FUNC}}", fn, "{{ARGS}}", app.String()))
}

// leanIdent quotes each component of name, so any name parses as one
// identifier.
func leanIdent(name string) (string, error) {
	parts := strings.Split(name, ".")
	for i, p := range parts {
		if p == "" || strings.ContainsAny(p, "«»\n") {
			return "", fmt.Errorf("invalid Lean name %q", name)
		}
		parts[i] = "«" + p + "»"
	}
	return strings.Join(parts, "."), nil
}

// UserLine maps a line of Text to the user's source. ok is false for lines
// golemma added.
func (w Wrapped) UserLine(line int) (int, bool) {
	if l := line - 1; l >= 1 && l <= w.headLines {
		return l, true
	}
	if i := line - w.bodyStart(); i >= 0 && i < w.bodyLines {
		return w.headLines + 1 + i, true
	}
	return 0, false
}

func fill(tmpl string, kv ...string) string {
	kv = append(kv, "{{MARKER}}", Marker)
	return strings.NewReplacer(kv...).Replace(tmpl)
}

// leanString quotes s as a Lean string literal. JSON escapes are valid
// Lean escapes.
func leanString(s string) string {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	enc.Encode(s)
	return strings.TrimSpace(b.String())
}
