package main

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestIsolatedCodex(t *testing.T) {
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(home, ".codex", "packages", "app-server-daemon")
	local := filepath.Join(home, "tools")
	release := filepath.Join(root, "releases", "sample")
	bin := filepath.Join(release, "bin")
	suffix := ""
	if runtime.GOOS == "windows" {
		suffix = ".exe"
	}
	write := func(dir, name, data string) string {
		t.Helper()
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(dir, name+suffix)
		if err := os.WriteFile(path, []byte(data), 0700); err != nil {
			t.Fatal(err)
		}
		return path
	}
	src := write(local, "codex", "version1")
	t.Setenv("PATH", local)
	check := func(command, want string) {
		t.Helper()
		if got := isolatedCodex(home, command); got != want {
			t.Fatalf("got %q, want %q", got, want)
		}
	}
	check("codex", "codex")
	dst := write(bin, "codex", "version2")
	if err := os.Symlink(release, filepath.Join(root, "current")); err != nil {
		if runtime.GOOS == "windows" {
			t.Skip(err)
		}
		t.Fatal(err)
	}
	write(bin, "codex-exec-server", "exec")
	write(bin, "codex-code-mode-host", "host")
	check(src, src) // same length, different build
	write(bin, "codex", "version1")
	check(src, dst)
	check("codex", dst)
	check(write(local, "claude", "version1"), filepath.Join(local, "claude"+suffix))
	if err := os.Remove(filepath.Join(bin, "codex-code-mode-host"+suffix)); err != nil {
		t.Fatal(err)
	}
	check(src, src)
	write(bin, "codex-code-mode-host", "host")
	write(local, "codex-code-mode-host", "host")
	write(local, "codex-exec-server", "exec")
	check("codex", "codex")
}
