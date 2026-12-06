package leanaux

import (
	"strings"
	"testing"
)

func TestWrapLines(t *testing.T) {
	for _, src := range []string{"a\nb", "a\nb\n"} {
		w := Axioms(src, "x")
		lines := strings.Split(w.Text, "\n")
		if lines[0] != "import Lean" || lines[1] != "a" || lines[2] != "b" {
			t.Fatalf("Text = %q", w.Text)
		}
		for line, want := range map[int]bool{1: false, 2: true, 3: true, 4: false} {
			got, ok := w.UserLine(line)
			if ok != want || (ok && got != line-1) {
				t.Errorf("src %q: UserLine(%d) = %d, %v", src, line, got, ok)
			}
		}
	}
}

func TestLeanString(t *testing.T) {
	if got := leanString("a\"b\\«c»<"); got != `"a\"b\\«c»<"` {
		t.Errorf("leanString = %s", got)
	}
}

func TestDeclarationsRange(t *testing.T) {
	w := Declarations("def a := 1\ndef b := 2")
	if !strings.Contains(w.Text, "line < 2 || r.range.pos.line > 3") {
		t.Errorf("range not filled:\n%s", w.Text)
	}
	if strings.Contains(w.Text, "{{") {
		t.Errorf("unfilled placeholder:\n%s", w.Text)
	}
}

func TestWrapEmpty(t *testing.T) {
	w := Axioms("", "x")
	if _, ok := w.UserLine(3); ok {
		t.Errorf("helper line counted as user line: %q", w.Text)
	}
}
