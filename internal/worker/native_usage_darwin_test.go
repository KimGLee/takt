package worker

import (
	"os"
	"os/exec"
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
