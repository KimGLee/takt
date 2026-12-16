package main

import (
	"bytes"
	"crypto/sha256"
	"io"
	"os"
	"os/exec"
	"path/filepath"
)

// Standalone Codex archives can omit the tools that --no-daemon starts
// beside the executable. Prefer the selected install. Only switch to the
// user's local Codex bundle when it contains that exact same executable.
func isolatedCodex(home, command string) string {
	if !filepath.IsAbs(home) || agentName("", command) != "codex" {
		return command
	}
	path, err := exec.LookPath(command)
	if err != nil {
		return command
	}
	path, err = filepath.EvalSymlinks(path)
	if err != nil || agentName("", path) != "codex" {
		return command
	}
	suffix := filepath.Ext(path)
	complete := func(dir string) bool {
		for _, name := range []string{"codex-code-mode-host", "codex-exec-server"} {
			if _, err := exec.LookPath(filepath.Join(dir, name+suffix)); err != nil {
				return false
			}
		}
		return true
	}
	if complete(filepath.Dir(path)) {
		return command
	}

	// Resolve current once, so an update cannot change the chosen version
	// between checking the binary and launching it.
	root := filepath.Join(home, ".codex", "packages", "app-server-daemon")
	release, err := filepath.EvalSymlinks(filepath.Join(root, "current"))
	if err != nil {
		return command
	}
	releases, err := filepath.EvalSymlinks(filepath.Join(root, "releases"))
	if err != nil || filepath.Dir(release) != releases {
		return command
	}
	dir := filepath.Join(release, "bin")
	bundled := filepath.Join(dir, "codex"+suffix)
	if _, err := exec.LookPath(bundled); err != nil || !complete(dir) {
		return command
	}
	a, err := os.Stat(path)
	if err != nil || !a.Mode().IsRegular() || a.Size() == 0 {
		return command
	}
	b, err := os.Stat(bundled)
	if err != nil || !b.Mode().IsRegular() || b.Size() != a.Size() {
		return command
	}
	digest := func(name string) []byte {
		f, err := os.Open(name)
		if err != nil {
			return nil
		}
		defer f.Close()
		h := sha256.New()
		if _, err := io.Copy(h, f); err != nil {
			return nil
		}
		return h.Sum(nil)
	}
	if sum := digest(path); sum != nil && bytes.Equal(sum, digest(bundled)) {
		return bundled
	}
	return command
}
