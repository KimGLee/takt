package worker

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"takt.now/takt/internal/gitship"
)

func TestLinuxShippedCheckout(t *testing.T) {
	for _, mode := range []string{"native", "sandbox"} {
		t.Run(mode, func(t *testing.T) {
			t.Setenv("TAKT_CACHE_DIR", t.TempDir())
			req, remote := withJob(t)
			req.RemoteGitURL = remote
			req.Command = `test -f prepared && git cat-file -e HEAD && cat "$TAKT_WITH_LIB/version" && echo "$CHECK"`
			req.Env = []string{"CHECK=forwarded"}
			req.PrepareCmd = "touch prepared"
			req.MemMB, req.Cores, req.TimeoutSec = 1024, 1, 30
			var out bytes.Buffer
			req.Features = []string{"linux-native"}
			t.Setenv("TAKT_LINUX_NATIVE", "")
			if res := RunExec(t.Context(), req, &out); res.InfraError == "" {
				t.Fatal("worker accepted disabled native job")
			}
			if mode == "sandbox" {
				req.Features = []string{"linux-sandbox", "mxc"}
				if os.Getenv("TAKT_MXC") == "" {
					if res := RunExec(t.Context(), req, &out); !strings.Contains(res.InfraError, "TAKT_MXC") {
						t.Fatal(res)
					}
					t.Skip("real MXC helper not configured")
				}
			} else {
				t.Setenv("TAKT_LINUX_NATIVE", "1")
				if os.Geteuid() == 0 {
					t.Skip("native jobs require an unprivileged user")
				}
			}
			res := RunExec(context.Background(), req, &out)
			if res.ExitCode != 0 || !strings.Contains(out.String(), "uncommitted") || !strings.Contains(out.String(), "forwarded") {
				t.Fatalf("%+v %s", res, out.String())
			}
		})
	}
}

func TestMXCStopsChildrenAndPreservesExit(t *testing.T) {
	if os.Getenv("TAKT_MXC") == "" {
		t.Skip("requires real MXC helper")
	}
	t.Setenv("TAKT_CACHE_DIR", t.TempDir())
	req, remote := withJob(t)
	req.RemoteGitURL = remote
	req.Features = []string{"linux-sandbox", "mxc"}
	req.MemMB, req.Cores, req.TimeoutSec = 256, 1, 30
	req.Command = "echo stderr-check >&2; exit 17"
	var out bytes.Buffer
	res := RunExec(t.Context(), req, &out)
	if res.ExitCode != 17 || !strings.Contains(out.String(), "stderr-check") {
		t.Fatalf("%+v %s", res, out.String())
	}
	req.JobID = "timeout-smoke"
	req.TimeoutSec = 1
	req.Command = "(sleep 2; touch escaped) & touch started; wait"
	res = RunExec(t.Context(), req, &out)
	if res.ExitCode == 0 {
		t.Fatal("timeout ignored")
	}
	root := gitship.JobRoot("", req.RepoID, req.JobID)
	repo := jobRepoRoot(root, req)
	if _, err := os.Stat(filepath.Join(repo, "started")); err != nil {
		t.Fatalf("command never ran: %v %+v %s", err, res, out.String())
	}
	time.Sleep(1500 * time.Millisecond)
	if _, err := os.Stat(filepath.Join(repo, "escaped")); !os.IsNotExist(err) {
		t.Fatal("descendant survived timeout")
	}
}

func TestMXCMemoryScope(t *testing.T) {
	if os.Getenv("TAKT_MXC") == "" || !systemdScopes() {
		t.Skip("requires MXC and systemd scopes")
	}
	t.Setenv("TAKT_CACHE_DIR", t.TempDir())
	req, remote := withJob(t)
	req.RemoteGitURL = remote
	req.JobID = "mxc-cap-" + strconv.Itoa(os.Getpid())
	req.Features = []string{"linux-sandbox", "mxc"}
	req.MemMB, req.Cores, req.TimeoutSec = 256, 1, 15
	req.Command = "touch ready; while ! test -f done; do sleep 0.1; done"
	var out bytes.Buffer
	finished := make(chan ExecResult, 1)
	go func() { finished <- RunExec(t.Context(), req, &out) }()
	repo := jobRepoRoot(gitship.JobRoot("", req.RepoID, req.JobID), req)
	for {
		select {
		case res := <-finished:
			t.Fatalf("exited early: %+v %s", res, out.String())
		case <-time.After(50 * time.Millisecond):
		}
		if _, err := os.Stat(filepath.Join(repo, "ready")); err == nil {
			break
		}
	}
	cg := scopeCgroup("takt-" + AttemptKey(req.JobID, req.Attempt))
	limit, err := os.ReadFile(filepath.Join(cg, "memory.max"))
	if err != nil || strings.TrimSpace(string(limit)) != strconv.Itoa(jobMemLimitMB(req.MemMB, false)*1024*1024) {
		t.Errorf("memory.max=%s err=%v", limit, err)
	}
	if err := os.WriteFile(filepath.Join(repo, "done"), nil, 0600); err != nil {
		t.Error(err)
	}
	if res := <-finished; res.ExitCode != 0 {
		t.Fatalf("%+v %s", res, out.String())
	}
}
