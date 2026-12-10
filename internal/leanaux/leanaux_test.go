package leanaux

import (
	"fmt"
	"strings"
	"testing"
)

// checkMapping verifies that UserLine maps every line of w.Text that came
// from src to that line of src, and covers each line of src once.
func checkMapping(t *testing.T, src string, w Wrapped) {
	t.Helper()
	srcLines := strings.Split(strings.TrimSuffix(src, "\n"), "\n")
	seen := make(map[int]bool)
	for i, text := range strings.Split(w.Text, "\n") {
		l, ok := w.UserLine(i + 1)
		if !ok {
			continue
		}
		if l < 1 || l > len(srcLines) || srcLines[l-1] != text || seen[l] {
			t.Fatalf("src %q: Text line %d %q maps to %d\n%s", src, i+1, text, l, w.Text)
		}
		seen[l] = true
	}
	if len(seen) != len(srcLines) {
		t.Errorf("src %q: mapped %d of %d lines\n%s", src, len(seen), len(srcLines), w.Text)
	}
}

func TestWrapLines(t *testing.T) {
	for _, src := range []string{
		"a\nb",
		"a\nb\n",
		"import Std\nimport Lean.Data\ndef x := 1\n",
		"-- c\n/- block\n -/ import A -- trailing\n\ntheorem t : True := trivial",
		"import A\npublic structure S where\n  v : Nat\n",
		"import A",
		"def «α» := 1\nimport? := 2",
	} {
		w := Eval(src, "1")
		if !strings.HasPrefix(w.Text, "import Lean\n") {
			t.Fatalf("Text = %q", w.Text)
		}
		checkMapping(t, src, w)
	}
}

func TestSplitHeader(t *testing.T) {
	for _, tt := range []struct{ src, head string }{
		{"def x := 1\n", ""},
		{"import A\nimport B\ndef x := 1\n", "import A\nimport B\n"},
		{"/- doc\nimport X -/\nimport A -- c\n\ndef x", "/- doc\nimport X -/\nimport A -- c\n"},
		{"import A\n/-! module doc -/\n", "import A\n"},
		{"import A\npublic structure S where\n  v : Nat\n", "import A\n"},
		{"import\n  A\ndef x", "import\n  A\n"},
		{"-- é\u0085\nimport A\nx", "-- é\u0085\nimport A\n"},
	} {
		head, body := splitHeader(tt.src)
		if head != tt.head || head+body != tt.src {
			t.Errorf("splitHeader(%q) = %q, %q", tt.src, head, body)
		}
	}
}

func TestLeanString(t *testing.T) {
	if got := leanString("a\"b\\«c»<"); got != `"a\"b\\«c»<"` {
		t.Errorf("leanString = %s", got)
	}
}

func TestDeclarationsRange(t *testing.T) {
	w := Declarations("import A\ndef a := 1\ndef b := 2")
	from, to := w.bodyStart(), w.bodyStart()+1
	lines := strings.Split(w.Text, "\n")
	if lines[from-1] != "def a := 1" || lines[to-1] != "def b := 2" {
		t.Errorf("body at %d..%d:\n%s", from, to, w.Text)
	}
	if !strings.Contains(w.Text, fmt.Sprintf("line < %d || r.range.pos.line > %d", from, to)) {
		t.Errorf("range not filled:\n%s", w.Text)
	}
	if strings.Contains(w.Text, "{{") {
		t.Errorf("unfilled placeholder:\n%s", w.Text)
	}
}

func TestWrapTrailingNewline(t *testing.T) {
	if n := Eval("def a := 1\ndef b := 2\n", "a").bodyLines; n != 2 {
		t.Errorf("bodyLines = %d, want 2", n)
	}
}

func TestReport(t *testing.T) {
	r, ok := Report("trace\n" + Marker + "[1]\n")
	if !ok || r != "[1]" {
		t.Errorf("Report = %q, %v", r, ok)
	}
	if _, ok := Report("no marker\n"); ok {
		t.Error("Report found a marker")
	}
}

func TestWrapEmpty(t *testing.T) {
	w := Eval("", "1")
	if _, ok := w.UserLine(w.bodyStart() + 1); ok {
		t.Errorf("helper line counted as user line: %q", w.Text)
	}
}

func TestLeanIdent(t *testing.T) {
	if got, err := leanIdent("Spec.step'"); err != nil || got != "«Spec».«step'»" {
		t.Errorf("got %q, %v", got, err)
	}
	for _, n := range []string{"", "a..b", "a»", "a\nb"} {
		if _, err := leanIdent(n); err == nil {
			t.Errorf("%q: no error", n)
		}
	}
}
