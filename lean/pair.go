package lean

import (
	"encoding/json"
	"fmt"
)

// Pair is Lean's α × β, written as a two-element JSON array.
// α × β × γ is Pair[A, Pair[B, C]], as in Lean.
type Pair[A, B any] struct {
	Fst A
	Snd B
}

func (p Pair[A, B]) MarshalJSON() ([]byte, error) {
	return json.Marshal([2]any{p.Fst, p.Snd})
}

func (p *Pair[A, B]) UnmarshalJSON(b []byte) error {
	var raw []json.RawMessage
	if err := json.Unmarshal(b, &raw); err != nil {
		return err
	}
	if len(raw) != 2 {
		return fmt.Errorf("lean: Pair: got %d elements, want 2", len(raw))
	}
	if err := json.Unmarshal(raw[0], &p.Fst); err != nil {
		return err
	}
	return json.Unmarshal(raw[1], &p.Snd)
}
