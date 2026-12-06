// Package positions converts between LSP positions (0-based line, UTF-16
// column) and golemma positions (1-based line, code point column).
package positions

import (
	"strings"
	"unicode/utf8"
)

// Text indexes the lines of a source string.
type Text struct {
	lines []string
}

// New splits src into lines.
func New(src string) Text {
	return Text{lines: strings.Split(src, "\n")}
}

// FromLSP converts an LSP position to a 1-based line and code point column.
// Positions past the end are clamped.
func (t Text) FromLSP(line, utf16Col int) (int, int) {
	if line < 0 {
		return 1, 0
	}
	if line >= len(t.lines) {
		last := len(t.lines) - 1
		return last + 1, utf8.RuneCountInString(t.lines[last])
	}
	col, units := 0, 0
	for _, r := range t.lines[line] {
		if units >= utf16Col {
			break
		}
		units += utf16Len(r)
		col++
	}
	return line + 1, col
}

// ToLSP converts a 1-based line and code point column to an LSP position.
func (t Text) ToLSP(line, col int) (int, int) {
	if line < 1 {
		return 0, 0
	}
	if line > len(t.lines) {
		line = len(t.lines)
	}
	units, i := 0, 0
	for _, r := range t.lines[line-1] {
		if i >= col {
			break
		}
		units += utf16Len(r)
		i++
	}
	return line - 1, units
}

func utf16Len(r rune) int {
	if r >= 0x10000 && r <= utf8.MaxRune {
		return 2
	}
	return 1
}
