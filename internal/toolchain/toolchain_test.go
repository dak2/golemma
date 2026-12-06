package toolchain

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func fakeLean(t *testing.T, dir string) string {
	t.Helper()
	p := filepath.Join(dir, "lean")
	if err := os.WriteFile(p, []byte("#!/bin/sh\necho 'Lean (version 0.0.0)'\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestFindElanHome(t *testing.T) {
	home := t.TempDir()
	bin := filepath.Join(home, "bin")
	os.Mkdir(bin, 0o755)
	lean := fakeLean(t, bin)
	t.Setenv("PATH", t.TempDir())
	t.Setenv("ELAN_HOME", home)

	tc, err := Find(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	want := Toolchain{Lean: lean, Lake: filepath.Join(bin, "lake"), Version: "Lean (version 0.0.0)"}
	if tc != want {
		t.Errorf("got %+v, want %+v", tc, want)
	}
}

func TestFindPathFirst(t *testing.T) {
	dir := t.TempDir()
	lean := fakeLean(t, dir)
	t.Setenv("PATH", dir)
	t.Setenv("ELAN_HOME", t.TempDir())

	tc, err := Find(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if tc.Lean != lean {
		t.Errorf("Lean = %s, want %s", tc.Lean, lean)
	}
}

func TestFindNotFound(t *testing.T) {
	home := t.TempDir()
	t.Setenv("PATH", t.TempDir())
	t.Setenv("ELAN_HOME", home)

	_, err := Find(context.Background())
	var nf *NotFoundError
	if !errors.As(err, &nf) {
		t.Fatalf("err = %v", err)
	}
	if want := filepath.Join(home, "bin", "lean"); len(nf.Searched) != 2 || nf.Searched[1] != want {
		t.Errorf("Searched = %v", nf.Searched)
	}
}

func TestFindVersionFails(t *testing.T) {
	dir := t.TempDir()
	script := "#!/bin/sh\necho 'warning: noise' >&2\necho 'error: no default toolchain configured' >&2\nexit 1\n"
	if err := os.WriteFile(filepath.Join(dir, "lean"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)

	_, err := Find(context.Background())
	if err == nil || !strings.HasSuffix(err.Error(), "error: no default toolchain configured") {
		t.Errorf("err = %v", err)
	}
}
