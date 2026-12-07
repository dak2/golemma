// Package leanaux builds Lean source that wraps user code with golemma's
// helper commands, and maps positions back to the user's source.
package leanaux

import (
	"bytes"
	_ "embed"
	"encoding/json"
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
	//go:embed declarations.lean
	declarationsLean string
	//go:embed eval.lean
	evalLean string
	//go:embed float.lean
	floatLean string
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
