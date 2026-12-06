//go:build unix

package golemma

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestLeanElaborate(t *testing.T) {
	s := startLean(t, Options{})
	defer s.Close()
	ctx := context.Background()

	res, err := s.Elaborate(ctx, "def x : Nat := 1\n#eval x + 1\n")
	if err != nil {
		t.Fatal(err)
	}
	if !res.Success() {
		t.Fatalf("errors: %+v", res.Errors())
	}
	infos := res.Infos()
	if len(infos) != 1 || strings.TrimSpace(infos[0].Text) != "2" {
		t.Fatalf("infos = %+v", infos)
	}
	if got := infos[0].Span.Start; got != (Pos{Line: 2, Column: 0}) {
		t.Errorf("info at %+v", got)
	}

	res, err = s.Elaborate(ctx, "def y : Nat := \"s\"\ntheorem t : 1 = 1 := sorry\n")
	if err != nil {
		t.Fatal(err)
	}
	if res.Success() || len(res.Errors()) != 1 || len(res.Warnings()) != 1 {
		t.Fatalf("messages = %+v", res.Messages)
	}
	if e := res.Errors()[0]; e.Span.Start.Line != 1 {
		t.Errorf("error at %+v", e.Span)
	}
	if w := res.Warnings()[0]; w.Span.Start.Line != 2 || !strings.Contains(w.Text, "sorry") {
		t.Errorf("warning = %+v", w)
	}
}

func TestLeanElaborateColumns(t *testing.T) {
	s := startLean(t, Options{})
	defer s.Close()
	// "𝔸" is one code point but two UTF-16 units.
	res, err := s.Elaborate(context.Background(), "def «𝔸» : Nat := 1\n#eval («𝔸» + undefinedName)\n")
	if err != nil {
		t.Fatal(err)
	}
	errs := res.Errors()
	if len(errs) == 0 {
		t.Fatal("no errors")
	}
	if got := errs[0].Span.Start; got != (Pos{Line: 2, Column: 13}) {
		t.Errorf("error at %+v, want 2:13: %s", got, errs[0].Text)
	}
}

func TestLeanDocumentReuse(t *testing.T) {
	s := startLean(t, Options{})
	defer s.Close()
	ctx := context.Background()
	d := s.Document("Reuse.lean")
	defer d.Close()

	src := "def a := 1\n#eval a\n"
	for i := range 2 {
		res, err := d.Elaborate(ctx, src)
		if err != nil {
			t.Fatal(err)
		}
		if len(res.Infos()) != 1 {
			t.Fatalf("call %d: messages = %+v", i, res.Messages)
		}
	}
	if d.version != 1 {
		t.Errorf("version = %d, want 1 (same text must not be resent)", d.version)
	}
	res, err := d.Elaborate(ctx, src+"#eval a + 1\n")
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Infos()) != 2 {
		t.Fatalf("messages = %+v", res.Messages)
	}
	if err := d.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Elaborate(ctx, src); !errors.Is(err, ErrClosed) {
		t.Errorf("after Close: %v", err)
	}
}

func TestLeanElaborateParallel(t *testing.T) {
	s := startLean(t, Options{Scratch: 3})
	defer s.Close()
	var wg sync.WaitGroup
	for i := range 6 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			res, err := s.Elaborate(context.Background(), fmt.Sprintf("#eval %d * 2\n", i))
			if err != nil {
				t.Error(err)
				return
			}
			if infos := res.Infos(); len(infos) != 1 || strings.TrimSpace(infos[0].Text) != fmt.Sprint(i*2) {
				t.Errorf("%d: %+v", i, res.Messages)
			}
		}()
	}
	wg.Wait()
}

func TestLeanElaborateTimeout(t *testing.T) {
	s := startLean(t, Options{})
	defer s.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	slow := "def spin : Nat → Nat\n  | 0 => 0\n  | n+1 => spin n\n#eval spin 100000000\n"
	_, err := s.Elaborate(ctx, slow)
	var te *TimeoutError
	if !errors.As(err, &te) {
		t.Fatalf("err = %v", err)
	}
	res, err := s.Elaborate(context.Background(), "#eval 1\n")
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Infos()) != 1 {
		t.Fatalf("after timeout: %+v", res.Messages)
	}
}

func TestLeanHeaderError(t *testing.T) {
	s := startLean(t, Options{})
	defer s.Close()
	ctx := context.Background()
	res, err := s.Elaborate(ctx, "import NoSuchModule\n#eval 1\n")
	if err != nil {
		t.Fatal(err)
	}
	if res.Success() {
		t.Fatalf("messages = %+v", res.Messages)
	}
	res, err = s.Elaborate(ctx, "#eval 1\n")
	if err != nil || len(res.Infos()) != 1 {
		t.Fatalf("after header error: %v %+v", err, res)
	}
}
