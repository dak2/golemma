package golemma

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"

	"github.com/dak2/golemma/internal/positions"
)

// Not retried in place: a stopped file worker restarts only on the next
// didChange, so the document is reopened.
const (
	codeWorkerExited  = -32901
	codeWorkerCrashed = -32902
)

// Document is a Lean source file open in the server. Lean reuses the
// unchanged prefix of the text between calls. Calls on one Document are
// serialized; separate Documents elaborate in parallel.
type Document struct {
	s    *Server
	name string
	uri  string
	lock chan struct{}

	open    bool
	closed  bool
	version int
	text    string
}

// Document returns the document named name, a path relative to the project
// root (or the working directory without a project). A name matching an
// existing file elaborates as that module. The document opens on first use.
// Use one Document per name: the server tracks a single text per URI.
func (s *Server) Document(name string) *Document {
	return &Document{
		s:    s,
		name: name,
		uri:  fileURI(filepath.Join(s.root, filepath.FromSlash(name))),
		lock: make(chan struct{}, 1),
	}
}

// Name returns the document name.
func (d *Document) Name() string { return d.name }

// Elaborate replaces the document text with src and returns Lean's messages.
func (d *Document) Elaborate(ctx context.Context, src string) (*Result, error) {
	return d.elaborate(ctx, "elaborate", src)
}

func (d *Document) elaborate(ctx context.Context, op, src string) (*Result, error) {
	var res *Result
	err := d.do(ctx, op, src, func(ctx context.Context) error {
		params := map[string]any{"uri": d.uri, "version": d.version}
		if err := d.s.call(ctx, op, "textDocument/waitForDiagnostics", params, nil); err != nil {
			return err
		}
		res = &Result{Source: src, Messages: d.s.messages(d.uri, d.version, src)}
		return nil
	})
	return res, err
}

// do sets the document text to src and runs f with the document locked.
func (d *Document) do(ctx context.Context, op, src string, f func(context.Context) error) error {
	ctx, cancel := d.s.withTimeout(ctx)
	defer cancel()
	if err := d.acquire(ctx); err != nil {
		return d.s.wrap(op, err)
	}
	defer d.release()
	if d.closed {
		return ErrClosed
	}
	if err := d.sync(ctx, op, src); err != nil {
		return err
	}
	err := f(ctx)
	var se *ServerError
	if errors.As(err, &se) && (se.Code == codeWorkerExited || se.Code == codeWorkerCrashed) {
		d.reset(ctx)
	}
	return err
}

// Close closes the document in the server. Later calls return ErrClosed.
func (d *Document) Close() error {
	ctx, cancel := d.s.withTimeout(context.Background())
	defer cancel()
	if err := d.acquire(ctx); err != nil {
		return d.s.wrap("close", err)
	}
	defer d.release()
	if d.closed {
		return nil
	}
	d.closed = true
	return d.reset(ctx)
}

func (d *Document) acquire(ctx context.Context) error {
	select {
	case d.lock <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (d *Document) release() { <-d.lock }

func (d *Document) sync(ctx context.Context, op, src string) error {
	if !d.open {
		d.version++
		err := d.s.notify(ctx, op, "textDocument/didOpen", map[string]any{
			"textDocument": map[string]any{
				"uri": d.uri, "languageId": "lean4", "version": d.version, "text": src,
			},
		})
		if err != nil {
			return err
		}
		d.open, d.text = true, src
		return nil
	}
	if src == d.text {
		return nil
	}
	d.version++
	// Not incremental: Lean diffs the full text itself and reuses the prefix.
	err := d.s.notify(ctx, op, "textDocument/didChange", map[string]any{
		"textDocument":   map[string]any{"uri": d.uri, "version": d.version},
		"contentChanges": []map[string]string{{"text": src}},
	})
	if err != nil {
		return err
	}
	d.text = src
	return nil
}

func (d *Document) reset(ctx context.Context) error {
	if !d.open {
		return nil
	}
	d.open, d.text = false, ""
	d.s.forgetDiagnostics(d.uri)
	return d.s.notify(ctx, "close", "textDocument/didClose", map[string]any{
		"textDocument": map[string]any{"uri": d.uri},
	})
}

type lspPos struct {
	Line      int `json:"line"`
	Character int `json:"character"`
}

type lspRange struct {
	Start lspPos `json:"start"`
	End   lspPos `json:"end"`
}

type lspDiagnostic struct {
	Range     lspRange  `json:"range"`
	FullRange *lspRange `json:"fullRange"`
	Severity  int       `json:"severity"`
	Message   string    `json:"message"`
}

type diagnostics struct {
	version int
	items   []lspDiagnostic
}

func (s *Server) publishDiagnostics(params json.RawMessage) {
	var p struct {
		URI         string          `json:"uri"`
		Version     *int            `json:"version"`
		Diagnostics []lspDiagnostic `json:"diagnostics"`
	}
	if err := json.Unmarshal(params, &p); err != nil {
		s.logger.Warn("golemma: bad publishDiagnostics", "err", err)
		return
	}
	s.diagMu.Lock()
	defer s.diagMu.Unlock()
	cur := s.diags[p.URI]
	v := cur.version
	if p.Version != nil {
		v = *p.Version
	}
	if v < cur.version {
		return
	}
	s.diags[p.URI] = diagnostics{version: v, items: p.Diagnostics}
}

func (s *Server) forgetDiagnostics(uri string) {
	s.diagMu.Lock()
	delete(s.diags, uri)
	s.diagMu.Unlock()
}

func (s *Server) messages(uri string, version int, src string) []Message {
	s.diagMu.Lock()
	d := s.diags[uri]
	s.diagMu.Unlock()
	if d.version != version {
		return nil
	}
	text := positions.New(src)
	conv := func(p lspPos) Pos {
		line, col := text.FromLSP(p.Line, p.Character)
		return Pos{Line: line, Column: col}
	}
	ms := make([]Message, 0, len(d.items))
	for _, it := range d.items {
		r := it.Range
		if it.FullRange != nil {
			r = *it.FullRange
		}
		ms = append(ms, Message{
			Severity: Severity(it.Severity),
			Text:     it.Message,
			Span:     Span{Start: conv(r.Start), End: conv(r.End)},
		})
	}
	sortMessages(ms)
	return ms
}
