package golemma

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

const fakeEnv = "GOLEMMA_FAKE_LSP"

func TestMain(m *testing.M) {
	if mode := os.Getenv(fakeEnv); mode != "" {
		fakeServer(mode)
		os.Exit(0)
	}
	os.Exit(m.Run())
}

// fakeServer is a minimal LSP server run by re-executing the test binary.
// mode selects the misbehavior under test.
func fakeServer(mode string) {
	switch mode {
	case "stubborn":
		signal.Ignore(syscall.SIGTERM)
	case "deaf":
		time.Sleep(time.Hour)
	}
	r := bufio.NewReader(os.Stdin)
	for {
		var n int
		for {
			line, err := r.ReadString('\n')
			if err != nil {
				os.Exit(0)
			}
			line = strings.TrimSpace(line)
			if line == "" {
				break
			}
			if v, ok := strings.CutPrefix(line, "Content-Length: "); ok {
				n, _ = strconv.Atoi(v)
			}
		}
		body := make([]byte, n)
		io.ReadFull(r, body)
		var msg struct {
			ID     json.RawMessage `json:"id"`
			Method string          `json:"method"`
		}
		json.Unmarshal(body, &msg)
		reply := func(result string) {
			b := fmt.Sprintf(`{"jsonrpc":"2.0","id":%s,"result":%s}`, msg.ID, result)
			fmt.Fprintf(os.Stdout, "Content-Length: %d\r\n\r\n%s", len(b), b)
		}
		switch {
		case msg.Method == "initialize" && mode == "noinit":
		case msg.Method == "initialize" && mode == "crash":
			fmt.Fprintln(os.Stderr, "PANIC at fake server")
			os.Exit(3)
		case msg.Method == "initialize":
			reply(`{"capabilities":{}}`)
		case msg.Method == "shutdown" && (mode == "hang" || mode == "stubborn"):
			// Not select {}: without -race the runtime aborts it as a deadlock.
			time.Sleep(time.Hour)
		case msg.Method == "shutdown":
			reply("null")
		case msg.Method == "exit":
			os.Exit(0)
		}
	}
}

func startFake(t *testing.T, mode string, opts Options) (*Server, error) {
	t.Helper()
	t.Setenv(fakeEnv, mode)
	// Not the race detector default: it delays exit by 1s, which looks like a hang.
	t.Setenv("GORACE", "atexit_sleep_ms=0")
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	s, err := start(context.Background(), opts, Toolchain{}, exe, nil)
	if s != nil {
		s.stopWait, s.termWait = time.Second, 200*time.Millisecond
	}
	return s, err
}

func TestStartClose(t *testing.T) {
	s, err := startFake(t, "ok", Options{})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	<-s.proc.Done()
	if err := s.proc.ExitErr(); err != nil {
		t.Errorf("exit: %v", err)
	}
	if err := s.Close(); err != nil {
		t.Errorf("second Close: %v", err)
	}
	if err := s.call(context.Background(), "x", "x", nil, nil); !errors.Is(err, ErrClosed) {
		t.Errorf("call after Close: %v", err)
	}
}

func TestStartCrash(t *testing.T) {
	_, err := startFake(t, "crash", Options{})
	var crashed *ServerCrashedError
	if !errors.As(err, &crashed) {
		t.Fatalf("err = %v", err)
	}
	if crashed.ExitErr == nil || !strings.Contains(crashed.Stderr, "PANIC at fake server") {
		t.Errorf("ExitErr = %v, Stderr = %q", crashed.ExitErr, crashed.Stderr)
	}
	if !strings.Contains(err.Error(), "PANIC at fake server") {
		t.Errorf("message lacks stderr: %v", err)
	}
}

func TestStartTimeout(t *testing.T) {
	_, err := startFake(t, "noinit", Options{Timeout: 100 * time.Millisecond})
	var te *TimeoutError
	if !errors.As(err, &te) || !errors.Is(err, context.DeadlineExceeded) || te.Op != "initialize" {
		t.Fatalf("err = %v", err)
	}
}

func TestStartUnresponsive(t *testing.T) {
	start := time.Now()
	_, err := startFake(t, "deaf", Options{Timeout: 100 * time.Millisecond})
	var te *TimeoutError
	if !errors.As(err, &te) {
		t.Fatalf("err = %v", err)
	}
	if d := time.Since(start); d > 2*time.Second {
		t.Errorf("Start took %v to fail", d)
	}
}

func TestCloseEscalates(t *testing.T) {
	for _, mode := range []string{"hang", "stubborn"} {
		t.Run(mode, func(t *testing.T) {
			s, err := startFake(t, mode, Options{})
			if err != nil {
				t.Fatal(err)
			}
			done := make(chan struct{})
			go func() { s.Close(); close(done) }()
			select {
			case <-done:
			case <-time.After(10 * time.Second):
				t.Fatal("Close did not return")
			}
			select {
			case <-s.proc.Done():
			default:
				t.Error("process still running")
			}
		})
	}
}
