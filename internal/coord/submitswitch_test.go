package coord

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"takt.now/takt/internal/model"
)

// With Submit jobs off for a machine, commands there (its token) run jobs
// on that machine only: they still read the fleet and cancel their own
// jobs, and can't send jobs elsewhere, cancel others' jobs or sleep other
// machines. It is on for every machine until someone turns it off, and
// only the coordinator's machine changes it.
func TestSubmitOffKeepsAMachinesCommandsToItself(t *testing.T) {
	c, cfg := remoteFleet(t)
	for _, m := range []model.Machine{
		{Name: "gpubox", OS: "linux", Online: true, Cores: 8, MemTotalMB: 16000, Features: []string{"linux", "on:gpubox"}},
		{Name: "tower", OS: "linux", Online: true, Cores: 8, MemTotalMB: 16000, Features: []string{"linux", "on:tower"}},
		{Name: "desk", OS: "linux", Online: true, Coordinator: true, Features: []string{"linux", "on:desk"}},
	} {
		if err := c.store.UpsertMachine(m); err != nil {
			t.Fatal(err)
		}
	}
	cl := NewRemoteClient(cfg)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	fleetJob := model.Job{Command: "echo hi", Kind: "submit-switch", Needs: model.Needs{Cores: 1, MemMB: 64}}
	hereJob := model.Job{Command: "echo hi", Kind: "submit-switch-here", Here: true, WorkDir: t.TempDir(), Needs: model.Needs{Cores: 1, MemMB: 64}}

	// On by default: a joined machine sends jobs to the fleet, as before.
	if m, _, _ := c.store.GetMachine("gpubox"); !m.MaySubmit() {
		t.Fatal("a machine nobody changed may not submit")
	}
	first, err := cl.Submit(ctx, fleetJob)
	if err != nil {
		t.Fatalf("submit with the setting on: %v", err)
	}
	if first.Submitter != "gpubox" {
		t.Fatalf("the job doesn't say which machine submitted it: %q", first.Submitter)
	}
	theirs, err := c.Submit(fleetJob) // from the coordinator's own machine
	if err != nil {
		t.Fatal(err)
	}

	// Only the coordinator's machine turns it off: not the machine itself.
	if err := cl.SetSubmit(ctx, "gpubox", false); err == nil || !strings.Contains(err.Error(), "coordinator's machine only") {
		t.Fatalf("a machine changed its own Submit jobs setting: %v", err)
	}
	if err := c.SetSubmit("desk", false, "a test"); err == nil {
		t.Fatal("Submit jobs went off for the coordinator's own machine")
	}
	if err := c.SetSubmit("gpubox", false, "a test"); err != nil {
		t.Fatal(err)
	}
	if err := cl.SetSubmit(ctx, "gpubox", true); err == nil {
		t.Fatal("a machine turned its own Submit jobs back on")
	}

	// Off: nothing that runs elsewhere, and the refusal says how to allow it.
	for what, j := range map[string]model.Job{"a fleet job": fleetJob, "a job sent to another machine": withPin(fleetJob, "tower")} {
		_, err := cl.Submit(ctx, j)
		if err == nil || !strings.Contains(err.Error(), "takt machine set gpubox --submit on") || !strings.Contains(err.Error(), "--here") {
			t.Errorf("%s from a machine with Submit jobs off: %v", what, err)
		}
	}
	// Jobs on itself still go: --here, and one sent to itself by name.
	mine, err := cl.Submit(ctx, hereJob)
	if err != nil {
		t.Fatalf("a --here job with Submit jobs off: %v", err)
	}
	if _, err := cl.Submit(ctx, withPin(fleetJob, "gpubox")); err != nil {
		t.Fatalf("a job sent to itself with Submit jobs off: %v", err)
	}
	// It reads the fleet, and cancels what it submitted, nothing else.
	if _, err := cl.Status(ctx); err != nil {
		t.Fatalf("status with Submit jobs off: %v", err)
	}
	if err := cl.Cancel(ctx, theirs.ID); err == nil || !strings.Contains(err.Error(), "only the jobs it submitted") {
		t.Fatalf("cancelled another machine's job: %v", err)
	}
	if j, _, _ := c.store.GetJob(theirs.ID); j.State == model.StateCancelled {
		t.Fatal("another machine's job was cancelled")
	}
	if err := cl.CancelGroup(ctx, theirs.ID); err != nil {
		t.Fatalf("an empty group: %v", err)
	}
	if err := cl.Cancel(ctx, mine.ID); err != nil {
		t.Fatalf("cancelling its own job: %v", err)
	}
	if err := cl.Cancel(ctx, first.ID); err != nil {
		t.Fatalf("cancelling a job it submitted before: %v", err)
	}
	if err := cl.Sleep(ctx, "tower"); err == nil || !strings.Contains(err.Error(), "may not sleep other machines") {
		t.Fatalf("slept another machine: %v", err)
	}
	if _, err := cl.Wake(ctx, "tower"); err == nil || !strings.Contains(err.Error(), "may not wake other machines") {
		t.Fatalf("woke another machine: %v", err)
	}

	// A probe keeps the setting, and turning it on restores everything.
	probed := model.Machine{Name: "gpubox"}
	cur, _, _ := c.store.GetMachine("gpubox")
	keepCoordinatorFields(&probed, cur)
	if probed.MaySubmit() {
		t.Fatal("a probe turned Submit jobs back on")
	}
	if err := c.SetSubmit("gpubox", true, "a test"); err != nil {
		t.Fatal(err)
	}
	if _, err := cl.Submit(ctx, fleetJob); err != nil {
		t.Fatalf("submit after turning it on again: %v", err)
	}
}

func withPin(j model.Job, machine string) model.Job {
	j.PinMachine = machine
	return j
}

// The dashboard's Submit jobs toggle does what takt machine set --submit
// does, from this machine's browser only.
func TestDashboardSubmitToggle(t *testing.T) {
	c, err := New(Config{StateDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	_ = c.store.UpsertMachine(model.Machine{Name: "laptop", OS: "linux"})
	srv := httptest.NewServer(c.WebHandler())
	defer srv.Close()
	post := func(body string, header bool) int {
		req, _ := http.NewRequest("POST", srv.URL+"/api/submit", strings.NewReader(body))
		if header {
			req.Header.Set("X-Takt", "1")
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp.StatusCode
	}
	if got := post(`{"machine":"laptop","on":false}`, false); got != http.StatusForbidden {
		t.Fatalf("without the dashboard's header: %d", got)
	}
	if got := post(`{"machine":"laptop","on":false}`, true); got != http.StatusOK {
		t.Fatalf("turning it off: %d", got)
	}
	if m, _, _ := c.store.GetMachine("laptop"); m.MaySubmit() {
		t.Fatal("the toggle changed nothing")
	}
	if got := post(`{"machine":"laptop","on":true}`, true); got != http.StatusOK {
		t.Fatalf("turning it on: %d", got)
	}
	if m, _, _ := c.store.GetMachine("laptop"); !m.MaySubmit() {
		t.Fatal("it stayed off")
	}
}
