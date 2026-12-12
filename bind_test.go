package golemma

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/dak2/golemma/lean"
)

type session struct{}

func (session) LeanType() string { return "Spec.Session" }

type event interface{ LeanType() string }

type ptrSession struct{}

func (*ptrSession) LeanType() string { return "Spec.Session" }

func lt(name string, args ...leanType) leanType { return leanType{Name: name, Args: args} }

func TestMatchType(t *testing.T) {
	ok := []struct {
		g reflect.Type
		l leanType
	}{
		{reflect.TypeFor[bool](), lt("Bool")},
		{reflect.TypeFor[string](), lt("String")},
		{reflect.TypeFor[uint32](), lt("Nat")},
		{reflect.TypeFor[int64](), lt("Int")},
		{reflect.TypeFor[float64](), lt("Float")},
		{reflect.TypeFor[struct{}](), lt("Unit")},
		{reflect.TypeFor[[]*uint64](), lt("List", lt("Option", lt("Nat")))},
		{reflect.TypeFor[[]string](), lt("Array", lt("String"))},
		{reflect.TypeFor[session](), lt("Spec.Session")},
		{reflect.TypeFor[ptrSession](), lt("Spec.Session")},
		{reflect.TypeFor[json.RawMessage](), lt("Prod", lt("Nat"), lt("Nat"))},
		{reflect.TypeFor[lean.Pair[uint64, lean.Pair[string, bool]]](), lt("Prod", lt("Nat"), lt("Prod", lt("String"), lt("Bool")))},
		{reflect.TypeFor[lean.UInt64](), lt("UInt64")},
		{reflect.TypeFor[lean.Nat](), lt("Nat")},
		{reflect.TypeFor[[]lean.Int](), lt("List", lt("Int"))},
		{reflect.TypeFor[any](), lt("Spec.Other")},
	}
	for _, c := range ok {
		if err := matchType(c.g, c.l, "arg 1"); err != nil {
			t.Errorf("%v vs %v: %v", c.g, c.l, err)
		}
	}
	bad := []struct {
		g    reflect.Type
		l    leanType
		path string
	}{
		{reflect.TypeFor[int](), lt("Nat"), "arg 1"},
		{reflect.TypeFor[uint64](), lt("String"), "arg 1"},
		{reflect.TypeFor[[]string](), lt("List", lt("Nat")), "arg 1 > element"},
		{reflect.TypeFor[*bool](), lt("Bool"), "arg 1"},
		{reflect.TypeFor[[]byte](), lt("List", lt("Nat")), "arg 1"},
		{reflect.TypeFor[session](), lt("Spec.Event"), "arg 1"},
		{reflect.TypeFor[struct{ X int }](), lt("Spec.Event"), "arg 1"},
		{reflect.TypeFor[event](), lt("Spec.Event"), "arg 1"},
		{reflect.TypeFor[uint8](), lt("UInt8"), "arg 1"},
		{reflect.TypeFor[uint64](), lt("UInt64"), "arg 1"},
		{reflect.TypeFor[lean.Pair[uint64, string]](), lt("Prod", lt("Nat"), lt("Nat")), "arg 1 > snd"},
		{reflect.TypeFor[lean.Pair[uint64, string]](), lt("List", lt("Nat")), "arg 1"},
		{reflect.TypeFor[lean.Nat](), lt("Int"), "arg 1"},
		{reflect.TypeFor[uint64](), lt("Option", lt("Nat")), "arg 1"},
		{reflect.TypeFor[*ptrSession](), lt("Spec.Session"), "arg 1"},
	}
	for _, c := range bad {
		err := matchType(c.g, c.l, "arg 1")
		if err == nil || err.Path != c.path {
			t.Errorf("%v vs %v: %v, want path %q", c.g, c.l, err, c.path)
		}
	}
}

func TestLeanTypeString(t *testing.T) {
	l := lt("List", lt("Option", lt("Nat")))
	if got := l.String(); got != "List (Option Nat)" {
		t.Errorf("got %q", got)
	}
	if got := signature([]leanType{lt("Nat"), l}, lt("Bool")); got != "Nat → (List (Option Nat)) → Bool" {
		t.Errorf("got %q", got)
	}
}

type withSlices struct {
	Log   []string
	Inner *withSlices `json:",omitempty"`
	Bytes []byte
	Any   any
	M     map[string][]int
	Arr   [1][]bool
	priv  []int
}

func TestEmptySlices(t *testing.T) {
	in := withSlices{Inner: &withSlices{}, Any: []string(nil), M: map[string][]int{"k": nil}}
	b, err := json.Marshal(emptySlices(reflect.ValueOf(in)).Interface())
	want := `{"Log":[],"Inner":{"Log":[],"Bytes":null,"Any":null,"M":null,"Arr":[[]]},"Bytes":null,"Any":[],"M":{"k":[]},"Arr":[[]]}`
	if err != nil || string(b) != want {
		t.Errorf("got %s, %v", b, err)
	}
	if in.Log != nil || in.Inner.Log != nil {
		t.Error("input modified")
	}
}

func TestEmptySlicesCycle(t *testing.T) {
	type node struct {
		Next *node
		Log  []string
	}
	n := &node{}
	n.Next = n
	if _, err := json.Marshal(emptySlices(reflect.ValueOf(n)).Interface()); err == nil {
		t.Error("cycle: no error")
	}
	s := []any{nil}
	s[0] = s
	if _, err := json.Marshal(emptySlices(reflect.ValueOf(s)).Interface()); err == nil {
		t.Error("slice cycle: no error")
	}
}

func TestEmptySlicesInPair(t *testing.T) {
	in := lean.Pair[[]string, *lean.Pair[[]int, bool]]{Snd: &lean.Pair[[]int, bool]{}}
	b, err := json.Marshal(emptySlices(reflect.ValueOf(in)).Interface())
	if err != nil || string(b) != `[[],[[],false]]` {
		t.Errorf("got %s, %v", b, err)
	}
}

type tagged struct{ V any }

func (tagged) LeanType() string { return "T" }

func (t tagged) MarshalJSON() ([]byte, error) { return json.Marshal(map[string]any{"t": t.V}) }

func TestEmptySlicesInLeanValue(t *testing.T) {
	in := []tagged{{V: struct{ L []int }{}}}
	b, err := json.Marshal(emptySlices(reflect.ValueOf(in)).Interface())
	if err != nil || string(b) != `[{"t":{"L":[]}}]` {
		t.Errorf("got %s, %v", b, err)
	}
}

type shaped struct{}

func (shaped) LeanType() string  { return "Spec.S" }
func (shaped) LeanShape() string { return "s" }

type ptrShaped struct{ shaped }

func (*ptrShaped) LeanShape() string { return "p" }

func TestShapes(t *testing.T) {
	typ := reflect.TypeFor[lean.Pair[[]*shaped, ptrShaped]]()
	var got []string
	for _, s := range shapes(typ, "arg 1", nil) {
		got = append(got, s.path+"="+s.v.LeanShape())
	}
	want := []string{"arg 1 > fst > element > value=s", "arg 1 > snd=p"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
	if s := shapes(reflect.TypeFor[[]session](), "result", nil); len(s) != 0 {
		t.Errorf("LeanType only: %v", s)
	}
}
