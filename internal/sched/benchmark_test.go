package sched

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"takt.now/takt/internal/model"
)

func burst(count, hosts int, measured bool) Snapshot {
	s := Snapshot{Now: time.Unix(1700000000, 0)}
	for i := range hosts {
		m := measuredMachine(120*1024, 0, nil)
		m.Name = fmt.Sprintf("worker-%d", i)
		m.MemMeasured = measured
		m.Docker = &model.DockerEngine{MemMB: 128 * 1024, CPUs: 24}
		s.Machines = append(s.Machines, m)
	}
	for i := range count {
		id := fmt.Sprintf("build-%04d", i)
		s.Queued = append(s.Queued, model.Job{ID: id, Kind: id, CreatedAt: s.Now, State: model.StateQueued, Priority: model.PriorityCheck, SnapshotRef: "snap", Container: &model.Container{}, Needs: model.Needs{Cores: 1, MemMB: 16 * 1024}})
	}
	return s
}

func BenchmarkPlan(b *testing.B) {
	for _, size := range [][2]int{{8, 3}, {64, 6}, {256, 16}} {
		b.Run(fmt.Sprintf("%dJobs%dHosts", size[0], size[1]), func(b *testing.B) {
			s := burst(size[0], size[1], true)
			b.ReportAllocs()
			for b.Loop() {
				if len(Plan(s)) == 0 {
					b.Fatal("no placements")
				}
			}
		})
	}
}

// This isolates memory admission. Every job takes ten minutes regardless
// of placement. CPU contention, cold caches and VM boots are not modeled.
func TestAdmissionReplay(t *testing.T) {
	for _, use := range []int{4, 8, 16} {
		for _, measured := range []bool{false, true} {
			s := burst(48, 1, measured)
			start := s.Now
			var waits []int
			peak := 0
			for tick := 0; ; tick++ {
				if tick > 600 {
					t.Fatal("stalled replay")
				}
				s.Now = start.Add(time.Duration(tick) * time.Minute)
				s.Running = slices.DeleteFunc(s.Running, func(j model.Job) bool { return s.Now.Sub(j.StartedAt) >= 10*time.Minute })
				if len(s.Running)+len(s.Queued) == 0 {
					break
				}
				m := &s.Machines[0]
				m.JobsMemMB = map[string]int{}
				for _, j := range s.Running {
					m.JobsMemMB[j.ID] = use * 1024
				}
				m.JobsUseMB = len(s.Running) * use * 1024
				m.MemAvailMB = 120*1024 - m.JobsUseMB
				for _, a := range Plan(s) {
					if a.Kind != ActionStart {
						continue
					}
					i := slices.IndexFunc(s.Queued, func(j model.Job) bool { return j.ID == a.JobID })
					if i < 0 {
						t.Fatal("unknown or duplicate placement")
					}
					j := s.Queued[i]
					j.Machine, j.State, j.StartedAt = a.Machine, model.StateRunning, s.Now
					s.Running = append(s.Running, j)
					s.Queued = slices.Delete(s.Queued, i, i+1)
					waits = append(waits, tick)
				}
				peak = max(peak, len(s.Running)*use)
			}
			if len(waits) != 48 || (measured && peak > 120) {
				t.Fatalf("jobs=%d peak=%d GiB", len(waits), peak)
			}
			slices.Sort(waits)
			d := s.Now.Sub(start)
			t.Logf("use=%dGiB measured=%t makespan=%v p95wait=%dm jobs/hour=%.1f peak=%dGiB exceedsAvailable=%t", use, measured, d, waits[45], 48/d.Hours(), peak, peak > 120)
		}
	}
}
