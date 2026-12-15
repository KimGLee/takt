package protect

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"syscall"
	"testing"
	"time"
)

// Stand in for cmd/takt's private watcher dispatch in a real subprocess.
func TestMain(m *testing.M) {
	if len(os.Args) >= 3 && os.Args[1] == "protect" && os.Args[2] == "--watch-session" {
		WatchSession(os.Args[3:])
		return
	}
	os.Exit(m.Run())
}

func TestSessionTree(t *testing.T) {
	ps := map[int]process{3: {parent: 1}, 4: {parent: 3}, 5: {parent: 4}, 6: {parent: 3}, 7: {parent: 1}, 8: {parent: 8}}
	mem := map[int]int64{3: 30, 4: 40, 5: 50, 6: 100, 7: 100, 8: 100}
	lookup := func(pid int) (int64, bool) { v, ok := mem[pid]; return v, ok }
	for _, tc := range []struct{ capKB, victim int }{{120, 0}, {119, 5}, {29, 3}} {
		if got := overLimit(ps, 3, 6, uint64(tc.capKB)<<10, lookup); got != tc.victim {
			t.Errorf("%d: got %d want %d", tc.capKB, got, tc.victim)
		}
	}
}

// Only synthetic subprocesses are watched. A runaway grandchild must go,
// while the agent survives with its PID and terminal unchanged.
func TestDarwinGuard(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	const arg = "-test.run=^TestDarwinGuard$"
	switch os.Getenv("TAKT_GUARD_TEST") {
	case "launch":
		os.Setenv("TAKT_GUARD_TEST", "agent")
		t.Fatal(RunAgent("sample", "", "128M", []string{exe, arg}))
	case "agent":
		if !SessionProtected(os.Getpid()) {
			t.Fatal("launcher lost its memory watcher")
		}
		r, err := ProtectSelf(os.Getpid())
		if err != nil || !r.AlreadyProtected {
			t.Fatalf("attach again: %+v %v", r, err)
		}
		c := exec.Command(exe, arg)
		c.Env = append(os.Environ(), "TAKT_GUARD_TEST=allocate")
		err = c.Run()
		if x, ok := err.(*exec.ExitError); !ok || x.Sys().(syscall.WaitStatus).Signal() != syscall.SIGKILL {
			t.Fatalf("expected the watcher to stop the child, got %v", err)
		}
	case "allocate":
		b := make([]byte, 152<<20)
		for i := 0; i < len(b); i += 4096 {
			b[i] = 1
		}
		time.Sleep(8 * time.Second)
		runtime.KeepAlive(b)
		t.Fatal("memory cap was not applied")
	default:
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		c := exec.CommandContext(ctx, exe, arg)
		c.Env = append(os.Environ(), "TAKT_GUARD_TEST=launch", fmt.Sprintf("HOME=%s", t.TempDir()))
		if out, err := c.CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
	}
}
