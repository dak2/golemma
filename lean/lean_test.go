package lean

import (
	"encoding/json"
	"math/big"
	"testing"
)

func roundTrip[T any](t *testing.T, v T, want string) T {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil || string(b) != want {
		t.Fatalf("marshal %v: %s, %v; want %s", v, b, err, want)
	}
	var got T
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatalf("unmarshal %s: %v", b, err)
	}
	return got
}

func TestPair(t *testing.T) {
	p := Pair[uint64, Pair[string, bool]]{1, Pair[string, bool]{"a", true}}
	if got := roundTrip(t, p, `[1,["a",true]]`); got != p {
		t.Errorf("got %+v", got)
	}
	var q Pair[int, int]
	for _, s := range []string{`[1]`, `[1,2,3]`, `{"Fst":1}`, `[1,"a"]`} {
		if err := json.Unmarshal([]byte(s), &q); err == nil {
			t.Errorf("%s: no error", s)
		}
	}
}

func TestUInt(t *testing.T) {
	if got := roundTrip(t, UInt64(1<<64-1), `"18446744073709551615"`); got != 1<<64-1 {
		t.Errorf("UInt64: %d", got)
	}
	if got := roundTrip(t, USize(3), `"3"`); got != 3 {
		t.Errorf("USize: %d", got)
	}
	var u UInt64
	for _, s := range []string{`3`, `"-1"`, `"18446744073709551616"`} {
		if err := json.Unmarshal([]byte(s), &u); err == nil {
			t.Errorf("%s: no error", s)
		}
	}
}

func TestBig(t *testing.T) {
	x, _ := new(big.Int).SetString("1267650600228229401496703205376", 10)
	n, err := NewNat(x)
	if err != nil {
		t.Fatal(err)
	}
	if got := roundTrip(t, n, x.String()); got.Big().Cmp(x) != 0 {
		t.Errorf("Nat: %s", got)
	}
	neg := new(big.Int).Neg(x)
	if got := roundTrip(t, NewInt(neg), neg.String()); got.Big().Cmp(neg) != 0 {
		t.Errorf("Int: %s", got)
	}
	if _, err := NewNat(neg); err == nil {
		t.Error("NewNat: negative accepted")
	}
	if got := roundTrip(t, Nat{}, `0`); got.String() != "0" {
		t.Errorf("zero: %s", got)
	}
	var m Nat
	for _, s := range []string{`-1`, `1.5`, `"1"`, `null`} {
		if err := json.Unmarshal([]byte(s), &m); err == nil {
			t.Errorf("%s: no error", s)
		}
	}
	x.SetInt64(1)
	if n.Big().Cmp(x) == 0 {
		t.Error("Nat shares its big.Int with the caller")
	}
}
