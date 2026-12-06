package lsp

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"testing"
	"time"
)

// peer is the server side of a Conn under test.
type peer struct {
	r *bufio.Reader
	w io.WriteCloser
}

func (p *peer) read(t *testing.T) message {
	t.Helper()
	body, err := readFrame(p.r)
	if err != nil {
		t.Fatalf("peer read: %v", err)
	}
	var m message
	if err := json.Unmarshal(body, &m); err != nil {
		t.Fatalf("peer decode: %v", err)
	}
	return m
}

func (p *peer) write(t *testing.T, v any) {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	if err := writeFrame(p.w, b); err != nil {
		t.Fatalf("peer write: %v", err)
	}
}

func newPair(t *testing.T, h Handler) (*Conn, *peer) {
	t.Helper()
	cr, sw := io.Pipe()
	sr, cw := io.Pipe()
	c := New(cr, cw, h, nil)
	t.Cleanup(func() {
		c.Close()
		sw.Close()
		cw.Close()
	})
	return c, &peer{r: bufio.NewReader(sr), w: sw}
}

func TestCall(t *testing.T) {
	c, p := newPair(t, nil)
	go func() {
		m := p.read(t)
		if m.Method != "echo" {
			t.Errorf("method = %q", m.Method)
		}
		p.write(t, map[string]any{"jsonrpc": "2.0", "id": m.ID, "result": m.Params})
	}()
	var got map[string]int
	if err := c.Call(context.Background(), "echo", map[string]int{"x": 1}, &got); err != nil {
		t.Fatal(err)
	}
	if got["x"] != 1 {
		t.Errorf("got %v", got)
	}
}

func TestCallError(t *testing.T) {
	c, p := newPair(t, nil)
	go func() {
		m := p.read(t)
		p.write(t, map[string]any{"jsonrpc": "2.0", "id": m.ID,
			"error": map[string]any{"code": -32801, "message": "content modified"}})
	}()
	err := c.Call(context.Background(), "x", nil, nil)
	var rpcErr *Error
	if !errors.As(err, &rpcErr) || rpcErr.Code != -32801 {
		t.Fatalf("err = %v", err)
	}
}

func TestCallOutOfOrder(t *testing.T) {
	c, p := newPair(t, nil)
	go func() {
		a, b := p.read(t), p.read(t)
		p.write(t, map[string]any{"jsonrpc": "2.0", "id": b.ID, "result": b.Method})
		p.write(t, map[string]any{"jsonrpc": "2.0", "id": a.ID, "result": a.Method})
	}()
	errc := make(chan error, 2)
	for _, m := range []string{"a", "b"} {
		go func() {
			var got string
			err := c.Call(context.Background(), m, nil, &got)
			if err == nil && got != m {
				err = errors.New("got " + got + ", want " + m)
			}
			errc <- err
		}()
	}
	for range 2 {
		if err := <-errc; err != nil {
			t.Error(err)
		}
	}
}

func TestCallCancel(t *testing.T) {
	c, p := newPair(t, nil)
	ctx, cancel := context.WithCancel(context.Background())
	errc := make(chan error, 1)
	go func() { errc <- c.Call(ctx, "slow", nil, nil) }()
	req := p.read(t)
	cancel()
	if err := <-errc; !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v", err)
	}
	m := p.read(t)
	var params struct{ ID json.RawMessage }
	json.Unmarshal(m.Params, &params)
	if m.Method != "$/cancelRequest" || string(params.ID) != string(req.ID) {
		t.Fatalf("got %s %s, want $/cancelRequest for %s", m.Method, m.Params, req.ID)
	}
}

func TestNotificationAndServerRequest(t *testing.T) {
	got := make(chan string, 1)
	_, p := newPair(t, func(method string, params json.RawMessage) {
		got <- method + string(params)
	})
	p.write(t, map[string]any{"jsonrpc": "2.0", "method": "note", "params": []int{1}})
	if s := <-got; s != "note[1]" {
		t.Errorf("handler got %q", s)
	}
	p.write(t, map[string]any{"jsonrpc": "2.0", "id": "r1", "method": "client/registerCapability"})
	m := p.read(t)
	if string(m.ID) != `"r1"` || string(m.Result) != "null" {
		t.Errorf("reply = id %s result %s", m.ID, m.Result)
	}
}

func TestPeerExitFailsPending(t *testing.T) {
	c, p := newPair(t, nil)
	errc := make(chan error, 1)
	go func() { errc <- c.Call(context.Background(), "x", nil, nil) }()
	p.read(t)
	p.w.Close()
	select {
	case err := <-errc:
		if !errors.Is(err, io.ErrUnexpectedEOF) {
			t.Fatalf("err = %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("pending call did not fail")
	}
	<-c.Done()
	if err := c.Call(context.Background(), "y", nil, nil); err == nil {
		t.Fatal("call after failure succeeded")
	}
}

func TestReadFrameBadHeader(t *testing.T) {
	for _, in := range []string{
		"Content-Length: x\r\n\r\n",
		"Content-Type: a\r\n\r\n{}",
		"garbage\r\n\r\n",
		"Content-Length: 10\r\n\r\n{}",
	} {
		if _, err := readFrame(bufio.NewReader(strings.NewReader(in))); err == nil {
			t.Errorf("readFrame(%q) succeeded", in)
		}
	}
}
