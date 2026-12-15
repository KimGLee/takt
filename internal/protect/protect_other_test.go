//go:build darwin || windows

package protect

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

// Run a copy of the test binary as a recognized agent and then run its
// hook. The hook must attach to that process and leave the cap in force
// after it exits. No real agent account, launcher or terminal is involved.
func TestAttachFromHook(t *testing.T) {
	const arg = "-test.run=^TestAttachFromHook$"
	const role = "TAKT_TEST_HOOK"
	switch os.Getenv(role) {
	case "hook":
		pid := os.Getppid()
		res, err := ProtectSelf(pid)
		if err != nil || !res.Protected || res.AgentPID != pid || res.AlreadyProtected {
			t.Fatalf("attach: %+v, %v", res, err)
		}
	case "agent":
		c := exec.Command(os.Getenv("TAKT_TEST_BINARY"), arg)
		c.Env = append(os.Environ(), role+"=hook")
		if out, err := c.CombinedOutput(); err != nil {
			t.Fatalf("hook: %v: %s", err, out)
		}
		if !SessionProtected(os.Getpid()) {
			t.Fatal("hook exited without a working session cap")
		}
		if SessionMemory(os.Getpid()) == 0 {
			t.Fatal("no session memory reading")
		}
		r, err := ProtectSelf(os.Getpid())
		if err != nil || !r.AlreadyProtected {
			t.Fatalf("reattach %+v: %v", r, err)
		}
	default:
		home := t.TempDir()
		exe, err := os.Executable()
		if err != nil {
			t.Fatal(err)
		}
		body, err := os.ReadFile(exe)
		if err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(home, "codex")
		if runtime.GOOS == "windows" {
			path += ".exe"
		}
		if err = os.WriteFile(path, body, 0700); err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		c := exec.CommandContext(ctx, path, arg)
		c.Env = append(os.Environ(), "HOME="+home, "TAKT_TEST_BINARY="+exe, role+"=agent")
		if out, err := c.CombinedOutput(); err != nil {
			t.Fatalf("agent: %v: %s", err, out)
		}
	}
}
