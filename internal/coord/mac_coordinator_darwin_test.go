package coord

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"takt.now/takt/internal/model"
)

// Run with TAKT_MXC set on a Mac. The coordinator and its worker have
// private state and a loopback TLS link. A second client ships via HTTPS.
func TestMacCoordinatorMXC(t *testing.T) {
	if os.Getenv("TAKT_MXC") == "" {
		t.Skip("set TAKT_MXC to the Mac adapter")
	}
	t.Setenv("TAKT_STATE_DIR", t.TempDir())
	t.Setenv("TAKT_CACHE_DIR", t.TempDir())
	t.Setenv("TAKT_CONFIG_DIR", t.TempDir())
	c, cfg := remoteFleet(t)
	linkWorker(t, c, "mini", true)
	cl := NewRemoteClient(cfg)
	ctx, cancel := context.WithTimeout(t.Context(), 70*time.Second)
	defer cancel()
	dir := gitRepo(t, map[string]string{"input": "initial", "takt.yml": "prepare: touch prepared\n"})
	if err := os.WriteFile(filepath.Join(dir, "input"), []byte("worktree"), 0644); err != nil {
		t.Fatal(err)
	}
	j := model.Job{Command: "test -f prepared && grep worktree input && uname -s", WorkDir: dir, Detached: true, Needs: model.Needs{Features: []string{"darwin"}, Cores: 1, MemMB: 768}}
	windows := model.Job{Command: "ver", WorkDir: dir, Needs: model.Needs{Features: []string{"windows"}}}
	if err := cl.Ship(ctx, &windows); err == nil || !strings.Contains(strings.ToLower(err.Error()), "windows") || windows.SnapshotRef != "" {
		t.Fatalf("Mac-only fleet should refuse Windows before shipping: %v, ref=%q", err, windows.SnapshotRef)
	} else {
		t.Logf("Windows on a Mac-only fleet: %v", err)
	}
	if err := cl.Ship(ctx, &j); err != nil {
		t.Fatal(err)
	}
	if j.Isolation != "sandbox" {
		t.Fatalf("expected MXC, got %q", j.Isolation)
	}
	job, err := cl.Submit(ctx, j)
	if err != nil {
		t.Fatal(err)
	}
	done, err := cl.Wait(ctx, job.ID)
	var logs strings.Builder
	if e := cl.StreamLogs(ctx, job.ID, &logs); e != nil {
		t.Fatal(e)
	}
	t.Logf("coordinator=%s worker=%s execution=%s output=%s", c.selfName(), done.Machine, done.Execution(), logs.String())
	if err != nil || c.selfName() != "mini" || done.Machine != "mini" || done.State != model.StateDone || done.Execution() != "MXC sandbox" || !strings.Contains(logs.String(), "worktree") || !strings.Contains(logs.String(), "Darwin") {
		t.Fatalf("%v %v %s", err, done.State, done.Reason)
	}
}
