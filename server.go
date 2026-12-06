// Package golemma drives the Lean 4 language server over JSON-RPC so that Go
// programs can elaborate Lean code and call Lean functions.
package golemma

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"github.com/dak2/golemma/internal/lsp"
	"github.com/dak2/golemma/internal/proc"
	"github.com/dak2/golemma/internal/toolchain"
)

const defaultTimeout = 60 * time.Second

// Options configures Start and ElaborateOnce.
type Options struct {
	// Project is the root of a Lake project. If empty, golemma runs
	// lean --server; otherwise lake serve in that directory.
	Project string
	// Timeout applies to calls whose ctx has no deadline. Zero means 60s.
	Timeout time.Duration
	// Scratch is the number of documents Server.Elaborate uses, and so its
	// parallelism. Zero means 1.
	Scratch int
	// Logger receives LSP traffic, Lean stderr and window/logMessage.
	// Nil discards them.
	Logger *slog.Logger
}

// Toolchain describes the Lean installation a Server uses.
type Toolchain struct {
	Lean    string
	Lake    string
	Version string
}

// Server is a running Lean language server. It is safe for concurrent use.
type Server struct {
	opts   Options
	tc     Toolchain
	logger *slog.Logger
	proc   *proc.Process
	conn   *lsp.Conn

	root    string
	scratch chan *Document

	scratchSeq atomic.Int64

	diagMu sync.Mutex
	diags  map[string]diagnostics

	closeOnce sync.Once
	closed    chan struct{}
	closeErr  error

	// Not configurable via Options: only tests shorten the stop sequence.
	stopWait, termWait time.Duration
}

// Start launches the Lean server and completes the LSP handshake.
func Start(ctx context.Context, opts Options) (*Server, error) {
	tc, err := FindToolchain(ctx)
	if err != nil {
		return nil, err
	}
	name, args := tc.Lean, []string{"--server", "-Dserver.reportDelayMs=0"}
	if opts.Project != "" {
		name, args = tc.Lake, []string{"serve", "--", "-Dserver.reportDelayMs=0"}
	}
	return start(ctx, opts, tc, name, args)
}

// FindToolchain looks for lean in PATH, then in $ELAN_HOME/bin (default
// ~/.elan/bin), and uses the lake next to it.
func FindToolchain(ctx context.Context) (Toolchain, error) {
	tc, err := toolchain.Find(ctx)
	if err != nil {
		var nf *toolchain.NotFoundError
		if errors.As(err, &nf) {
			return Toolchain{}, &ToolchainNotFoundError{Searched: nf.Searched}
		}
		return Toolchain{}, err
	}
	return Toolchain(tc), nil
}

func start(ctx context.Context, opts Options, tc Toolchain, name string, args []string) (*Server, error) {
	if opts.Timeout <= 0 {
		opts.Timeout = defaultTimeout
	}
	if opts.Scratch <= 0 {
		opts.Scratch = 1
	}
	logger := opts.Logger
	if logger == nil {
		logger = slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	var rootURI any
	root, err := os.Getwd()
	if err != nil {
		return nil, err
	}
	if opts.Project != "" {
		root, err = filepath.Abs(opts.Project)
		if err != nil {
			return nil, err
		}
		opts.Project = root
		rootURI = fileURI(root)
	}

	p, err := proc.Start(name, args, opts.Project, logger)
	if err != nil {
		return nil, err
	}
	s := &Server{
		opts:     opts,
		tc:       tc,
		logger:   logger,
		proc:     p,
		root:     root,
		scratch:  make(chan *Document, opts.Scratch),
		diags:    make(map[string]diagnostics),
		closed:   make(chan struct{}),
		stopWait: 5 * time.Second,
		termWait: 2 * time.Second,
	}
	s.conn = lsp.New(p.Stdout, p.Stdin, s.handle, logger)

	params := map[string]any{
		"processId": os.Getpid(),
		"rootUri":   rootURI,
		"capabilities": map[string]any{
			"textDocument": map[string]any{
				"publishDiagnostics": map[string]any{"versionSupport": true},
			},
		},
		"initializationOptions": map[string]any{"hasWidgets": false},
	}
	if err := s.call(ctx, "initialize", "initialize", params, nil); err != nil {
		s.abort()
		return nil, err
	}
	if err := s.notify(ctx, "initialize", "initialized", struct{}{}); err != nil {
		s.abort()
		return nil, err
	}
	for range opts.Scratch {
		s.scratch <- s.newScratch()
	}
	return s, nil
}

// Elaborate elaborates src in a scratch document and returns Lean's
// messages. At most Options.Scratch calls run in parallel.
func (s *Server) Elaborate(ctx context.Context, src string) (res *Result, err error) {
	err = s.withScratch(ctx, "elaborate", func(ctx context.Context, d *Document) error {
		res, err = d.Elaborate(ctx, src)
		return err
	})
	return res, err
}

func (s *Server) withScratch(ctx context.Context, op string, f func(context.Context, *Document) error) error {
	ctx, cancel := s.withTimeout(ctx)
	defer cancel()
	var d *Document
	select {
	case d = <-s.scratch:
	case <-ctx.Done():
		return s.wrap(op, ctx.Err())
	}
	err := f(ctx, d)
	if err != nil && ctx.Err() != nil {
		// Not reused: Lean may still be elaborating the old text.
		d.Close()
		d = s.newScratch()
	}
	s.scratch <- d
	return err
}

func (s *Server) newScratch() *Document {
	n := s.scratchSeq.Add(1)
	return s.Document(fmt.Sprintf("GolemmaScratch%d.lean", n))
}

// Toolchain returns the Lean installation the server runs.
func (s *Server) Toolchain() Toolchain { return s.tc }

// Close shuts the server down and stops the process and its descendants:
// shutdown, exit, close stdin, wait 5s, SIGTERM, wait 2s, SIGKILL.
// The returned error reports a failed shutdown handshake; the process is
// stopped regardless.
func (s *Server) Close() error {
	s.closeOnce.Do(func() {
		ctx, cancel := context.WithTimeout(context.Background(), s.stopWait)
		defer cancel()
		err := s.call(ctx, "shutdown", "shutdown", nil, nil)
		if err == nil {
			err = s.notify(ctx, "shutdown", "exit", nil)
		}
		var crashed *ServerCrashedError
		if errors.As(err, &crashed) {
			err = nil
		}
		s.stop(s.stopWait)
		s.closeErr = err
	})
	return s.closeErr
}

// abort stops a server whose handshake failed.
func (s *Server) abort() {
	// Not Close: the server is dead or unresponsive, so shutdown and the
	// graceful wait would only delay Start's error.
	s.closeOnce.Do(func() { s.stop(0) })
}

func (s *Server) stop(wait time.Duration) {
	close(s.closed)
	s.proc.Stop(wait, s.termWait)
	s.conn.Close()
}

func (s *Server) withTimeout(ctx context.Context) (context.Context, context.CancelFunc) {
	if _, ok := ctx.Deadline(); ok {
		return context.WithCancel(ctx)
	}
	return context.WithTimeout(ctx, s.opts.Timeout)
}

func (s *Server) call(ctx context.Context, op, method string, params, result any) error {
	if s.isClosed() {
		return ErrClosed
	}
	ctx, cancel := s.withTimeout(ctx)
	defer cancel()
	return s.wrap(op, s.conn.Call(ctx, method, params, result))
}

func (s *Server) notify(ctx context.Context, op, method string, params any) error {
	if s.isClosed() {
		return ErrClosed
	}
	ctx, cancel := s.withTimeout(ctx)
	defer cancel()
	return s.wrap(op, s.conn.Notify(ctx, method, params))
}

func (s *Server) isClosed() bool {
	select {
	case <-s.closed:
		return true
	default:
		return false
	}
}

func (s *Server) wrap(op string, err error) error {
	if err == nil {
		return nil
	}
	var rpcErr *lsp.Error
	switch {
	case errors.As(err, &rpcErr):
		return &ServerError{Op: op, Code: rpcErr.Code, Message: rpcErr.Message, Data: rpcErr.Data}
	case errors.Is(err, context.DeadlineExceeded):
		return &TimeoutError{Op: op, Err: err}
	case errors.Is(err, context.Canceled):
		return err
	case errors.Is(err, lsp.ErrClosed) || s.isClosed():
		return ErrClosed
	}
	// Not reported immediately: the exit status usually arrives just after EOF.
	select {
	case <-s.proc.Done():
	case <-time.After(time.Second):
	}
	return &ServerCrashedError{Op: op, Err: err, ExitErr: s.exitErr(), Stderr: s.proc.Stderr()}
}

func (s *Server) exitErr() error {
	select {
	case <-s.proc.Done():
		return s.proc.ExitErr()
	default:
		return nil
	}
}

func (s *Server) handle(method string, params json.RawMessage) {
	switch method {
	case "textDocument/publishDiagnostics":
		s.publishDiagnostics(params)
	case "window/logMessage":
		var m struct {
			Type    int    `json:"type"`
			Message string `json:"message"`
		}
		if err := json.Unmarshal(params, &m); err != nil {
			s.logger.Warn("lean log: bad params", "err", err)
			return
		}
		s.logger.Info("lean log", "type", m.Type, "message", m.Message)
	default:
		s.logger.Debug("lean notification", "method", method)
	}
}
