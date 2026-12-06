//go:build unix

package proc

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestStdio(t *testing.T) {
	p, err := Start("sh", []string{"-c", "cat; echo bye >&2"}, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	io.WriteString(p.Stdin, "hello")
	p.Stdin.Close()
	out, _ := io.ReadAll(p.Stdout)
	<-p.Done()
	if string(out) != "hello" {
		t.Errorf("stdout = %q", out)
	}
	p.Stop(time.Second, time.Second)
	if got := p.Stderr(); got != "bye\n" {
		t.Errorf("stderr = %q", got)
	}
	if _, err := p.Stdout.Read(make([]byte, 1)); !errors.Is(err, os.ErrClosed) {
		t.Errorf("read after Stop: %v", err)
	}
}

func TestStopEscalates(t *testing.T) {
	for name, script := range map[string]string{
		"stdin":   "cat >/dev/null",
		"sigterm": "sleep 60 & wait",
		"sigkill": "trap '' TERM; sleep 60 & wait; sleep 60",
	} {
		t.Run(name, func(t *testing.T) {
			p, err := Start("sh", []string{"-c", script}, "", nil)
			if err != nil {
				t.Fatal(err)
			}
			start := time.Now()
			p.Stop(200*time.Millisecond, 200*time.Millisecond)
			if d := time.Since(start); d > 5*time.Second {
				t.Errorf("Stop took %v", d)
			}
			select {
			case <-p.Done():
			default:
				t.Error("process still running")
			}
		})
	}
}

func TestStopKillsDescendants(t *testing.T) {
	pidFile := filepath.Join(t.TempDir(), "pid")
	p, err := Start("sh", []string{"-c", "sleep 60 & echo $! > " + pidFile + "; wait"}, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	var pid int
	for range 100 {
		b, _ := os.ReadFile(pidFile)
		if pid, err = strconv.Atoi(strings.TrimSpace(string(b))); err == nil {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if pid == 0 {
		t.Fatal("child pid not written")
	}
	p.Stop(100*time.Millisecond, 100*time.Millisecond)
	for range 100 {
		if syscall.Kill(pid, 0) != nil {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Errorf("descendant %d still alive", pid)
}

func TestStderrTail(t *testing.T) {
	var tl tail
	tl.Write(strings.Repeat("a", stderrTail))
	tl.Write("bc")
	got := tl.String()
	if len(got) != stderrTail || !strings.HasSuffix(got, "abc") {
		t.Errorf("len = %d, suffix = %q", len(got), got[len(got)-3:])
	}
}
