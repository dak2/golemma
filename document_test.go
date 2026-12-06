package golemma

import (
	"encoding/json"
	"testing"
)

func TestDiagnosticsVersioning(t *testing.T) {
	s := &Server{diags: make(map[string]diagnostics)}
	pub := func(v string, msg string) {
		s.publishDiagnostics(json.RawMessage(`{"uri":"u",` + v + `"diagnostics":[{"range":{"start":{"line":0,"character":0},"end":{"line":0,"character":1}},"severity":1,"message":"` + msg + `"}]}`))
	}
	pub(`"version":2,`, "v2")
	pub(`"version":1,`, "stale")
	pub(``, "unversioned")

	ms := s.messages("u", 2, "x")
	if len(ms) != 1 || ms[0].Text != "unversioned" {
		t.Fatalf("messages = %+v", ms)
	}
	if ms := s.messages("u", 3, "x"); ms != nil {
		t.Errorf("future version = %+v", ms)
	}
}

func TestMessagesPreferFullRangeAndSort(t *testing.T) {
	s := &Server{diags: make(map[string]diagnostics)}
	s.publishDiagnostics(json.RawMessage(`{"uri":"u","version":1,"diagnostics":[
		{"range":{"start":{"line":1,"character":2},"end":{"line":1,"character":2}},
		 "fullRange":{"start":{"line":1,"character":0},"end":{"line":1,"character":4}},
		 "severity":2,"message":"b"},
		{"range":{"start":{"line":0,"character":1},"end":{"line":0,"character":2}},"severity":3,"message":"a"}]}`))
	ms := s.messages("u", 1, "xyz\nabcd")
	want := []Message{
		{Severity: SeverityInformation, Text: "a", Span: Span{Pos{1, 1}, Pos{1, 2}}},
		{Severity: SeverityWarning, Text: "b", Span: Span{Pos{2, 0}, Pos{2, 4}}},
	}
	if len(ms) != 2 || ms[0] != want[0] || ms[1] != want[1] {
		t.Errorf("got %+v, want %+v", ms, want)
	}
}
