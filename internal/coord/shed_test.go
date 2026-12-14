package coord

import (
	"strings"
	"testing"
	"time"

	"takt.now/takt/internal/model"
	"takt.now/takt/internal/sched"
)

func TestAMachineShortOfMemorySendsOneJobBackAtATime(t *testing.T) {
	c := &Coordinator{shedAt: map[string]time.Time{}, requeueing: map[string]string{}}
	now := time.Date(2026, 12, 14, 2, 20, 0, 0, time.UTC)
	chalk := model.Machine{Name: "chalk", OS: "linux", Online: true, MemTotalMB: 63488, MemAvailMB: 9000, MemPSI: 42}
	calm := model.Machine{Name: "flow", OS: "linux", Online: true, MemTotalMB: 32768, MemAvailMB: 20000, MemPSI: 1}
	running := []model.Job{
		{ID: "render-1", Machine: "chalk", Priority: model.PriorityCheck, StartedAt: now.Add(-time.Hour)},
		{ID: "render-2", Machine: "chalk", Priority: model.PriorityCheck, StartedAt: now.Add(-10 * time.Minute)},
		{ID: "build", Machine: "flow", Priority: model.PriorityIdle, StartedAt: now.Add(-time.Minute)},
	}
	machines := []model.Machine{chalk, calm}

	shed := c.shedForMemoryLocked(machines, running, now)
	if len(shed) != 1 || shed[0].job.ID != "render-2" || shed[0].m.Name != "chalk" {
		t.Fatalf("shed %+v, want render-2 from chalk only", shed)
	}
	if want := "chalk was short of memory (memory pressure 42% outside its jobs)"; !strings.HasPrefix(shed[0].note, want) {
		t.Fatalf("note %q, want it to start %q", shed[0].note, want)
	}
	// Still short a moment later: wait for the first one's memory to come back.
	if again := c.shedForMemoryLocked(machines, running, now.Add(5*time.Second)); len(again) != 0 {
		t.Fatalf("sent another before the cooldown: %+v", again)
	}
	// Still short after the cooldown: the next one goes.
	c.requeueing["render-2"] = "going back to the queue"
	later := c.shedForMemoryLocked(machines, running, now.Add(sched.ShedCooldown))
	if len(later) != 1 || later[0].job.ID != "render-1" {
		t.Fatalf("after the cooldown: %+v, want render-1", later)
	}
}
