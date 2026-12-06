package positions

import "testing"

func TestRoundTrip(t *testing.T) {
	// "é" as e + combining acute is two code points; "𝔸" needs a surrogate pair.
	src := "def x := 1\nα 𝔸 é b\n"
	tests := []struct {
		line, utf16 int
		wantLine    int
		wantCol     int
	}{
		{0, 0, 1, 0},
		{0, 4, 1, 4},
		{1, 0, 2, 0},
		{1, 2, 2, 2},  // after "α "
		{1, 4, 2, 3},  // after "α 𝔸"
		{1, 5, 2, 4},  // after "α 𝔸 "
		{1, 7, 2, 6},  // after combining mark
		{1, 9, 2, 8},  // end of line
		{1, 99, 2, 8}, // clamped to end of line
		{2, 0, 3, 0},
	}
	text := New(src)
	for _, tt := range tests {
		line, col := text.FromLSP(tt.line, tt.utf16)
		if line != tt.wantLine || col != tt.wantCol {
			t.Errorf("FromLSP(%d, %d) = %d:%d, want %d:%d", tt.line, tt.utf16, line, col, tt.wantLine, tt.wantCol)
		}
		if tt.utf16 > 9 {
			continue
		}
		l, u := text.ToLSP(line, col)
		if l != tt.line || u != tt.utf16 {
			t.Errorf("ToLSP(%d, %d) = %d:%d, want %d:%d", line, col, l, u, tt.line, tt.utf16)
		}
	}
}

func TestClampLine(t *testing.T) {
	text := New("ab\ncd")
	if l, c := text.FromLSP(5, 0); l != 2 || c != 2 {
		t.Errorf("FromLSP past end = %d:%d", l, c)
	}
	if l, c := text.FromLSP(-1, 3); l != 1 || c != 0 {
		t.Errorf("FromLSP negative = %d:%d", l, c)
	}
	if l, u := text.ToLSP(9, 1); l != 1 || u != 1 {
		t.Errorf("ToLSP past end = %d:%d", l, u)
	}
}
