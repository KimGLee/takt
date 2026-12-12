package sched

import (
	"testing"
	"time"

	"takt.now/takt/internal/model"
)

func actionFor(acts []Action, id string) (Action, bool) {
	for _, a := range acts {
		if a.JobID == id {
			return a, true
		}
	}
	return Action{}, false
}

// A large job that can't start yet never keeps a machine idle: the jobs
// queued behind it that fit start there, however long it has waited. When
// room frees up, the large job, ahead in the queue, takes it first.
func TestLargeWaitingJobDoesNotBlockTheQueue(t *testing.T) {
	now := time.Now()
	machines := []model.Machine{{Name: "big", OS: "linux", Cores: 24, MemTotalMB: 63488, MemAvailMB: 24000, Online: true}}
	running := []model.Job{{ID: "r", Machine: "big", State: model.StateRunning, Needs: model.Needs{Cores: 4, MemMB: 28672}, StartedAt: now.Add(-20 * time.Minute)}}
	large := model.Job{ID: "large", Kind: "app: layout sweep", Priority: model.PriorityCheck, State: model.StateQueued,
		Needs: model.Needs{Cores: 4, MemMB: 28672}, CreatedAt: now.Add(-time.Hour)}
	queued := []model.Job{large}
	for _, id := range []string{"s1", "s2"} {
		queued = append(queued, model.Job{ID: id, Priority: model.PriorityCheck, State: model.StateQueued,
			Needs: model.Needs{Cores: 6, MemMB: 6144}, CreatedAt: now.Add(-30 * time.Minute)})
	}

	acts := Plan(Snapshot{Now: now, Machines: machines, Running: running, Queued: queued})
	if a, ok := actionFor(acts, "large"); ok && a.Kind == ActionStart {
		t.Fatalf("the large job started without room: %+v", a)
	}
	for _, id := range []string{"s1", "s2"} {
		if a, _ := actionFor(acts, id); a.Kind != ActionStart || a.Machine != "big" {
			t.Fatalf("%s didn't start on big beside the waiting large job: %+v", id, acts)
		}
	}

	// The running job ends: the large job, first in the queue, starts.
	machines[0].MemAvailMB = 52000
	acts = Plan(Snapshot{Now: now, Machines: machines, Queued: queued})
	if a, _ := actionFor(acts, "large"); a.Kind != ActionStart || a.Machine != "big" {
		t.Fatalf("the large job didn't start once big freed up: %+v", acts)
	}
}
