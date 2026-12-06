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

// Marker prefixes the info message a helper command reports its JSON with.
const Marker = "golemma-result:"

// Not inserted after the user's imports: a fixed first line keeps the
// user's positions a plain line offset away.
const header = "import Lean\n"

var headerLines = strings.Count(header, "\n")

var (
	//go:embed axioms.lean
	axiomsLean string
	//go:embed declarations.lean
	declarationsLean string
)

// Wrapped is user source with golemma's header and trailing commands.
type Wrapped struct {
	Text      string
	userLines int
}

func wrap(src, cmd string) Wrapped {
	if !strings.HasSuffix(src, "\n") {
		src += "\n"
	}
	return Wrapped{Text: header + src + cmd, userLines: strings.Count(src, "\n")}
}

// Axioms wraps src with a command reporting the axioms name depends on.
func Axioms(src, name string) Wrapped {
	return wrap(src, fill(axiomsLean, "{{NAME}}", leanString(name)))
}

// Declarations wraps src with a command reporting every declaration in src
// and its axioms.
func Declarations(src string) Wrapped {
	w := wrap(src, "")
	from, to := headerLines+1, headerLines+w.userLines
	w.Text += fill(declarationsLean, "{{FROM}}", strconv.Itoa(from), "{{TO}}", strconv.Itoa(to))
	return w
}

// UserLine maps a line of Text to the user's source. ok is false for lines
// golemma added.
func (w Wrapped) UserLine(line int) (int, bool) {
	l := line - headerLines
	return l, l >= 1 && l <= w.userLines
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
