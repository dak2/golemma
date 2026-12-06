//go:build unix

package golemma

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

// startLean starts a real Lean server, or skips when Lean is not installed.
func startLean(t *testing.T, opts Options) *Server {
	t.Helper()
	s, err := Start(context.Background(), opts)
	var nf *ToolchainNotFoundError
	if errors.As(err, &nf) {
		t.Skip(err)
	}
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestLeanStartClose(t *testing.T) {
	s := startLean(t, Options{})
	if v := s.Toolchain().Version; !strings.HasPrefix(v, "Lean (version 4.") {
		t.Errorf("Version = %q", v)
	}
	pid := s.proc.Pid()
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if err := s.proc.ExitErr(); err != nil {
		t.Errorf("lean exit: %v", err)
	}
	if syscall.Kill(-pid, 0) == nil {
		t.Errorf("process group %d still alive", pid)
	}
}

func TestLeanStartProject(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "lakefile.toml"), []byte("name = \"demo\"\n"), 0o644)
	s := startLean(t, Options{Project: dir})
	pid := s.proc.Pid()
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if syscall.Kill(-pid, 0) == nil {
		t.Errorf("process group %d still alive", pid)
	}
}
