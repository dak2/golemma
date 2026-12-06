// Package lsp implements the JSON-RPC 2.0 transport used by the Lean
// language server: Content-Length framing, request/response matching and
// notification dispatch.
package lsp

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"sync"
)

// ErrClosed is returned by calls made after Close.
var ErrClosed = errors.New("lsp: connection closed")

// Error is a JSON-RPC error response.
type Error struct {
	Code    int64           `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data,omitempty"`
}

func (e *Error) Error() string {
	return fmt.Sprintf("lsp: %s (code %d)", e.Message, e.Code)
}

// Handler receives server notifications. It runs on the read goroutine and
// must not block.
type Handler func(method string, params json.RawMessage)

type message struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method,omitempty"`
	Params  json.RawMessage `json:"params,omitempty"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *Error          `json:"error,omitempty"`
}

type response struct {
	result json.RawMessage
	err    error
}

// Conn is a JSON-RPC connection. It is safe for concurrent use.
type Conn struct {
	out     chan []byte
	handler Handler
	logger  *slog.Logger

	mu      sync.Mutex
	nextID  int64
	pending map[int64]chan response

	done    chan struct{}
	err     error
	errOnce sync.Once
}

// New starts reading from r and writing to w. handler may be nil.
// logger may be nil.
func New(r io.Reader, w io.Writer, handler Handler, logger *slog.Logger) *Conn {
	if logger == nil {
		logger = slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	c := &Conn{
		out:     make(chan []byte),
		handler: handler,
		logger:  logger,
		pending: make(map[int64]chan response),
		done:    make(chan struct{}),
	}
	go c.readLoop(bufio.NewReader(r))
	go c.writeLoop(w)
	return c
}

// Done is closed when the connection stops.
func (c *Conn) Done() <-chan struct{} { return c.done }

// Close stops the connection. Pending calls fail with ErrClosed.
func (c *Conn) Close() { c.fail(ErrClosed) }

// Call sends a request and decodes its result into result, which may be nil.
// When ctx ends first, Call sends $/cancelRequest and returns ctx.Err().
func (c *Conn) Call(ctx context.Context, method string, params, result any) error {
	c.mu.Lock()
	if c.pending == nil {
		c.mu.Unlock()
		return c.err
	}
	c.nextID++
	id := c.nextID
	ch := make(chan response, 1)
	c.pending[id] = ch
	c.mu.Unlock()

	body, err := json.Marshal(struct {
		JSONRPC string `json:"jsonrpc"`
		ID      int64  `json:"id"`
		Method  string `json:"method"`
		Params  any    `json:"params,omitempty"`
	}{"2.0", id, method, params})
	if err != nil {
		c.forget(id)
		return err
	}
	if err := c.send(ctx, body); err != nil {
		c.forget(id)
		return err
	}
	select {
	case resp := <-ch:
		if resp.err != nil {
			return resp.err
		}
		if result == nil || len(resp.result) == 0 {
			return nil
		}
		return json.Unmarshal(resp.result, result)
	case <-ctx.Done():
		c.forget(id)
		// Not awaited: the server may be stuck, and the caller must return now.
		go c.Notify(context.Background(), "$/cancelRequest", map[string]int64{"id": id})
		return ctx.Err()
	}
}

// Notify sends a notification.
func (c *Conn) Notify(ctx context.Context, method string, params any) error {
	body, err := json.Marshal(struct {
		JSONRPC string `json:"jsonrpc"`
		Method  string `json:"method"`
		Params  any    `json:"params,omitempty"`
	}{"2.0", method, params})
	if err != nil {
		return err
	}
	return c.send(ctx, body)
}

func (c *Conn) send(ctx context.Context, body []byte) error {
	select {
	case c.out <- body:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	case <-c.done:
		return c.err
	}
}

func (c *Conn) forget(id int64) {
	c.mu.Lock()
	delete(c.pending, id)
	c.mu.Unlock()
}

// fail stops the connection with err and fails every pending call.
func (c *Conn) fail(err error) {
	c.errOnce.Do(func() {
		c.mu.Lock()
		c.err = err
		pending := c.pending
		c.pending = nil
		c.mu.Unlock()
		close(c.done)
		for _, ch := range pending {
			ch <- response{err: err}
		}
	})
}

func (c *Conn) writeLoop(w io.Writer) {
	for {
		select {
		case body := <-c.out:
			c.logger.Debug("lsp send", "body", string(body))
			if err := writeFrame(w, body); err != nil {
				c.fail(fmt.Errorf("lsp: write: %w", err))
				return
			}
		case <-c.done:
			return
		}
	}
}

func (c *Conn) readLoop(r *bufio.Reader) {
	for {
		body, err := readFrame(r)
		if err != nil {
			if errors.Is(err, io.EOF) {
				err = io.ErrUnexpectedEOF
			}
			c.fail(fmt.Errorf("lsp: read: %w", err))
			return
		}
		c.logger.Debug("lsp recv", "body", string(body))
		var msg message
		if err := json.Unmarshal(body, &msg); err != nil {
			c.fail(fmt.Errorf("lsp: decode: %w", err))
			return
		}
		c.dispatch(&msg)
	}
}

func (c *Conn) dispatch(msg *message) {
	switch {
	case msg.Method != "" && msg.ID != nil:
		// Not handled per method: golemma registers no capabilities, so null suffices.
		reply, _ := json.Marshal(struct {
			JSONRPC string          `json:"jsonrpc"`
			ID      json.RawMessage `json:"id"`
			Result  any             `json:"result"`
		}{"2.0", msg.ID, nil})
		go c.send(context.Background(), reply)
	case msg.Method != "":
		if c.handler != nil {
			c.handler(msg.Method, msg.Params)
		}
	default:
		var id int64
		if err := json.Unmarshal(msg.ID, &id); err != nil {
			c.logger.Warn("lsp: response with unknown id", "id", string(msg.ID))
			return
		}
		c.mu.Lock()
		ch, ok := c.pending[id]
		delete(c.pending, id)
		c.mu.Unlock()
		if !ok {
			return
		}
		if msg.Error != nil {
			ch <- response{err: msg.Error}
		} else {
			ch <- response{result: msg.Result}
		}
	}
}
