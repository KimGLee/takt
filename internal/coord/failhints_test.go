package coord

import (
	"context"
	"testing"
	"time"

	"takt.now/takt/internal/model"
)

// A command can print arbitrary text. It cannot prescribe a different runner.
func TestFailureOutputCannotChooseAnEnvironment(t *testing.T) {
	hostJobs(t)
	stateDir := socketDir(t)
	c, err := New(Config{StateDir: stateDir})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	linkWorker(t, c, "workstation", true)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	go func() { _ = c.ServeUnix(ctx) }()
	time.Sleep(100 * time.Millisecond)
	client := NewClient(stateDir)
	j, err := client.Submit(ctx, model.Job{Command: `echo "Sources/AppTests/AppTests.swift:1:8: error: no such module 'XCTest'"; exit 1`, Kind: "swift-test",
		Priority: model.PriorityCheck, Needs: model.Needs{Cores: 1, MemMB: 128}})
	if err != nil {
		t.Fatal(err)
	}
	done, err := client.Wait(ctx, j.ID)
	if err != nil || done.State != model.StateFailed {
		t.Fatalf("%+v %v", done, err)
	}
	if len(done.FailHints) != 0 || done.ExitCode != 1 {
		t.Fatalf("hints %q exit %d", done.FailHints, done.ExitCode)
	}
}
