package sched

import (
	"testing"
	"time"

	"takt.now/takt/internal/model"
)

// A big GPU job that has waited is not overtaken by small ones behind it
// that would fit in the GPU memory left; jobs that need no GPU still start.
func TestAWaitingGPUJobIsNotOvertakenBySmallerOnes(t *testing.T) {
	now := time.Now()
	box := model.Machine{Name: "box", OS: "linux", Online: true, Cores: 24, MemTotalMB: 96000, MemAvailMB: 80000,
		Features: []string{"linux", "cuda"}, GPUs: []model.GPU{{Vendor: "nvidia", Model: "gpu", Driver: "nvidia", MemMB: 24000, Caps: []string{"cuda"}}}}
	job := func(id string, prio model.Priority, gpuMB int, age time.Duration) model.Job {
		j := model.Job{ID: id, State: model.StateQueued, Priority: prio, CreatedAt: now.Add(-age), Here: true, Machine: "box",
			Needs: model.Needs{Cores: 1, MemMB: 1024, GPUMemMB: gpuMB}}
		if gpuMB > 0 {
			j.Needs.Features = []string{"cuda"}
		}
		return j
	}
	running := job("r", model.PriorityCheck, 20000, time.Hour)
	running.State, running.StartedAt = model.StateRunning, now.Add(-time.Hour)
	if box.TotalGPUMemMB("cuda") != 24000 {
		t.Skip("this fixture's GPU isn't counted here")
	}
	started := func(queued ...model.Job) map[string]bool {
		out := map[string]bool{}
		for _, a := range Plan(Snapshot{Now: now, Machines: []model.Machine{box}, Running: []model.Job{running}, Queued: queued}) {
			if a.Kind == ActionStart {
				out[a.JobID] = true
			}
		}
		return out
	}
	big := job("big", model.PriorityShip, 8000, 5*time.Minute)
	small := job("small", model.PriorityCheck, 2000, time.Minute)
	plain := job("plain", model.PriorityCheck, 0, time.Minute)
	got := started(big, small, plain)
	if got["big"] || got["small"] || !got["plain"] {
		t.Fatalf("started %v: want only the job that needs no GPU", got)
	}
	// A job that only just arrived holds nothing yet.
	big.CreatedAt = now.Add(-5 * time.Second)
	if got := started(big, small); !got["small"] {
		t.Fatalf("started %v: a job that just arrived held the GPU", got)
	}
}
