// Package proc runs a child process with piped stdio and stops it together
// with its descendants.
package proc

import (
	"bufio"
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"sync"
	"time"
)

const stderrTail = 64 << 10

// Process is a running child process.
type Process struct {
	Stdin  io.WriteCloser
	Stdout io.ReadCloser

	cmd     *exec.Cmd
	done    chan struct{}
	err     error
	stderr  tail
	drained chan struct{}
}

// Start runs name with args in dir. logger may be nil.
func Start(name string, args []string, dir string, logger *slog.Logger) (*Process, error) {
	if logger == nil {
		logger = slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	setGroup(cmd)

	// Not StdoutPipe/StderrPipe: Wait would close them before the last message
	// is read, and would block while descendants still hold them.
	outR, outW, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	errR, errW, err := os.Pipe()
	if err != nil {
		outR.Close()
		outW.Close()
		return nil, err
	}
	cmd.Stdout = outW
	cmd.Stderr = errW
	stdin, err := cmd.StdinPipe()
	if err == nil {
		err = cmd.Start()
	}
	outW.Close()
	errW.Close()
	if err != nil {
		outR.Close()
		errR.Close()
		return nil, err
	}

	p := &Process{Stdin: stdin, Stdout: outR, cmd: cmd, done: make(chan struct{}), drained: make(chan struct{})}
	go p.drain(errR, logger)
	go func() {
		p.err = cmd.Wait()
		close(p.done)
	}()
	return p, nil
}

// Done is closed when the process exits.
func (p *Process) Done() <-chan struct{} { return p.done }

// ExitErr is the result of waiting for the process. It is valid after Done.
func (p *Process) ExitErr() error { return p.err }

// Stderr returns the last 64 KiB written to stderr. After the process
// exits, it waits briefly for the remaining output.
func (p *Process) Stderr() string {
	select {
	case <-p.done:
		// Not waited forever: a surviving descendant may keep stderr open.
		t := time.NewTimer(time.Second)
		defer t.Stop()
		select {
		case <-p.drained:
		case <-t.C:
		}
	default:
	}
	return p.stderr.String()
}

// Stop closes stdin and waits up to wait for the process to exit, then sends
// SIGTERM to its process group, waits up to termWait, and finally sends SIGKILL.
// It closes Stdout last, so reads after Stop fail with os.ErrClosed.
func (p *Process) Stop(wait, termWait time.Duration) {
	p.Stdin.Close()
	if !p.waitFor(wait) {
		terminate(p.cmd)
		if !p.waitFor(termWait) {
			kill(p.cmd)
			<-p.done
		}
	}
	// Not left to the exit status: descendants may outlive the leader.
	kill(p.cmd)
	// Not left to the reader: nothing else closes it, so each Process would leak a descriptor.
	p.Stdout.Close()
}

func (p *Process) waitFor(d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-p.done:
		return true
	case <-t.C:
		return false
	}
}

func (p *Process) drain(r io.ReadCloser, logger *slog.Logger) {
	defer close(p.drained)
	defer r.Close()
	br := bufio.NewReader(r)
	for {
		line, err := br.ReadString('\n')
		if line != "" {
			p.stderr.Write(line)
			logger.Debug("lean stderr", "line", line)
		}
		if err != nil {
			if !errors.Is(err, io.EOF) && !errors.Is(err, os.ErrClosed) {
				logger.Debug("lean stderr read", "err", err)
			}
			return
		}
	}
}

// tail keeps the last stderrTail bytes written to it.
type tail struct {
	mu  sync.Mutex
	buf []byte
}

func (t *tail) Write(s string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.buf = append(t.buf, s...)
	if n := len(t.buf) - stderrTail; n > 0 {
		t.buf = append(t.buf[:0], t.buf[n:]...)
	}
}

func (t *tail) String() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return string(t.buf)
}

// Pid returns the process ID, which is also its process group ID on unix.
func (p *Process) Pid() int { return p.cmd.Process.Pid }

// CommandContext is exec.CommandContext, except that canceling ctx kills the
// whole process group rather than only the leader.
func CommandContext(ctx context.Context, name string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, name, args...)
	setGroup(cmd)
	cmd.Cancel = func() error {
		kill(cmd)
		return nil
	}
	// Not unbounded: a descendant holding stdout open would block Wait forever.
	cmd.WaitDelay = 2 * time.Second
	return cmd
}
