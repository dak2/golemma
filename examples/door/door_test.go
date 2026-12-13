package door

import (
	"context"
	"encoding/json"
	"errors"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/dak2/golemma"
)

func startLean(t *testing.T) *golemma.Server {
	t.Helper()
	s, err := golemma.Start(context.Background(), golemma.Options{})
	var nf *golemma.ToolchainNotFoundError
	if errors.As(err, &nf) {
		t.Skip(err)
	}
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

// js shows v as JSON. Not %v: it prints State{StateClosed{}} as {V:{}}.
func js(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

// randomEvent draws codes from a small range so that unlock sometimes
// matches the lock code.
func randomEvent(r *rand.Rand) Event {
	code := r.Uint64N(3)
	switch r.IntN(4) {
	case 0:
		return Event{EventPush{}}
	case 1:
		return Event{EventPull{}}
	case 2:
		return Event{EventLock{Code: code}}
	}
	return Event{EventUnlock{Code: code}}
}

// TestLeanStepMatchesSpec runs random event sequences through Step, sends
// every (state, event) pair to Lean's step in one batch, and fails on the
// first pair where they differ.
func TestLeanStepMatchesSpec(t *testing.T) {
	s := startLean(t)
	ctx := context.Background()
	f, err := BindFuncs(ctx, s)
	if err != nil {
		t.Fatal(err)
	}
	type trace struct{ run, step int }
	var (
		states []State
		events []Event
		got    []State
		traces []trace
	)
	r := rand.New(rand.NewPCG(1, 2))
	for run := range 200 {
		state := State{StateClosed{}}
		for step := range 10 {
			e := randomEvent(r)
			states = append(states, state)
			events = append(events, e)
			traces = append(traces, trace{run, step})
			state = Step(state, e)
			got = append(got, state)
		}
	}
	want, err := f.StepBatch(ctx, states, events)
	if err != nil {
		t.Fatal(err)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("run %d step %d: %s on %s: Go %s, Lean %s",
				traces[i].run, traces[i].step, js(events[i]), js(states[i]), js(got[i]), js(want[i]))
		}
	}
}

// TestLeanSpecProved checks that the theorem in door.lean is proved without
// sorry, so the spec the Go code is compared with holds.
func TestLeanSpecProved(t *testing.T) {
	s := startLean(t)
	axs, err := s.Axioms(context.Background(), "locked_stays_shut", golemmaSource)
	if err != nil {
		t.Fatal(err)
	}
	if slices.Contains(axs, "sorryAx") {
		t.Errorf("locked_stays_shut uses sorry: %v", axs)
	}
}
