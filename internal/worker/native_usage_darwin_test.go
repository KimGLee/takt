package worker

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"strings"
	"testing"
)

func TestNativeMacProcessTreeCanBeMeasured(t *testing.T) {
	cmd := exec.Command("/bin/sleep", "20")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	}()
	procs := listProcs()
	if procs[cmd.Process.Pid].ppid != os.Getpid() {
		t.Fatal("ps did not report the native child")
	}
	if memory, _ := nativeTreeUsage(procs, os.Getpid()); memory == 0 {
		t.Fatal("the native child did not contribute memory")
	}
}

func TestNativeMacShippedCheckout(t *testing.T) {
	t.Setenv("TAKT_CACHE_DIR", t.TempDir())
	req, remote := withJob(t)
	req.RemoteGitURL, req.NativeMac = remote, true
	req.Command = "test -f prepared && cat \"$TAKT_WITH_LIB/version\""
	req.PrepareCmd = "touch prepared"
	req.MemMB, req.Cores = 1024, 1
	var out bytes.Buffer
	res := RunExec(context.Background(), req, &out)
	if res.ExitCode != 0 || !strings.Contains(out.String(), "uncommitted") {
		t.Fatalf("%+v %s", res, out.String())
	}
	for _, on := range []bool{false, true} {
		if err := writeCapabilities(Capabilities{MacOSVMs: &on}); err != nil {
			t.Fatal(err)
		}
		if res := RunExec(context.Background(), req, &out); res.InfraError == "" {
			t.Fatalf("accepted native work after mode changed: %+v", res)
		}
	}
}
