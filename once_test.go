package golemma

import (
	"slices"
	"testing"
)

func TestParseJSONMessages(t *testing.T) {
	out := `{"severity":"error","data":"bad","pos":{"line":2,"column":3},"endPos":{"line":2,"column":5}}

{"severity":"warning","data":"hdr","pos":{"line":1,"column":0},"endPos":null}
`
	ms, err := parseJSONMessages([]byte(out))
	if err != nil {
		t.Fatal(err)
	}
	want := []Message{
		{Severity: SeverityError, Text: "bad", Span: Span{Pos{2, 3}, Pos{2, 5}}},
		{Severity: SeverityWarning, Text: "hdr", Span: Span{Pos{1, 0}, Pos{1, 0}}},
	}
	if !slices.Equal(ms, want) {
		t.Errorf("got %+v, want %+v", ms, want)
	}
	if _, err := parseJSONMessages([]byte("not json\n")); err == nil {
		t.Error("non-JSON output accepted")
	}
}
