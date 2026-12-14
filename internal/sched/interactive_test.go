package sched

import (
	"strings"
	"testing"
	"time"

	"takt.now/takt/internal/model"
)

func on(on bool) *bool { return &on }

func TestInteractiveModeKeepsCoresAndMemoryForThePerson(t *testing.T) {
	cases := []struct {
		cores, want int
	}{{24, 2}, {8, 2}, {6, 2}, {4, 1}, {2, 1}, {1, 0}}
	for _, c := range cases {
		m := model.Machine{Cores: c.cores, Interactive: on(true)}
		if got := InteractiveCores(m); got != c.want {
			t.Errorf("%d cores in Interactive mode keep %d, want %d", c.cores, got, c.want)
		}
	}
	if got := InteractiveCores(model.Machine{Cores: 24}); got != 0 {
		t.Errorf("a machine not in Interactive mode keeps %d cores", got)
	}

	now := time.Now()
	job := model.Job{ID: "j", Kind: "build"}
	m := model.Machine{Name: "laptop", Cores: 8, MemTotalMB: 32768, MemAvailMB: 30000, Online: true, Interactive: on(true)}

	// 6 of 8 cores are bookable: 4 reserved leaves 2, so a 2-core job fits
	// and a 4-core one only overcommits.
	if !MachineFitsNow(m, Usage{Cores: 4}, job, model.Needs{Cores: 2, MemMB: 1024}, now) {
		t.Fatal("2 of the 6 bookable cores free didn't take a 2-core job")
	}
	if !overcommits(m, Usage{Cores: 4}, 4) {
		t.Fatal("4+4 cores on a Interactive machine that books 6 didn't count as overcommitting")
	}
	if overcommits(model.Machine{Cores: 8}, Usage{Cores: 4}, 4) {
		t.Fatal("4+4 of 8 cores overcommitted without Interactive mode")
	}

	// Overcommitting stops at the bookable share of measured CPU (75% of
	// 8 cores), not at 85%.
	m.CPUUsePct = 55
	if MachineFitsNow(m, Usage{Cores: 6}, job, model.Needs{Cores: 2, MemMB: 1024}, now) {
		t.Fatal("a Interactive machine at 55% CPU took 2 more of 8 cores, past 75%")
	}
	plain := m
	plain.Interactive = on(false)
	if !MachineFitsNow(plain, Usage{Cores: 8}, job, model.Needs{Cores: 2, MemMB: 1024}, now) {
		t.Fatal("without Interactive mode 55% CPU plus 2 of 8 cores should still fit under 85%")
	}
	// Refusals check the elastic least, 1 core: 70% + 12% is past 75%.
	m.CPUUsePct = 70
	if got := explainRefusal(m, Usage{Cores: 6}, job, model.Needs{Cores: 2, MemMB: 1024}, now); !strings.Contains(got, "0 of 8 cores free") || !strings.Contains(got, "2 more kept for interactive use") {
		t.Fatalf("refusal %q doesn't say Interactive keeps 2 cores", got)
	}

	// 4 GB stays unbooked, and free.
	m.CPUUsePct = 10
	if MachineFitsNow(m, Usage{MemMB: 26000}, job, model.Needs{Cores: 1, MemMB: 4096}, now) {
		t.Fatal("a Interactive machine booked into the 4 GB it keeps")
	}
	if !MachineFitsNow(plain, Usage{MemMB: 26000}, job, model.Needs{Cores: 1, MemMB: 4096}, now) {
		t.Fatal("without Interactive mode 6.7 GB unbooked should take a 4 GB job")
	}
	m.MemAvailMB = 7000
	if MachineFitsNow(m, Usage{}, job, model.Needs{Cores: 1, MemMB: 4096}, now) {
		t.Fatal("a Interactive machine with 7 GB free took a 4 GB job, leaving under 4 GB")
	}
	if got := explainRefusal(m, Usage{}, job, model.Needs{Cores: 1, MemMB: 4096}, now); !strings.Contains(got, "plus 4 GB kept for interactive use") {
		t.Fatalf("refusal %q doesn't keep 4 GB free", got)
	}

	// A job bigger than what a small Interactive machine books never fits there.
	small := model.Machine{Name: "small-laptop", Cores: 4, MemTotalMB: 8192, MemAvailMB: 8000, Online: true, Laptop: true}
	if MachineFitsStatic(small, job, model.Needs{Cores: 8, MemMB: 1024}, now) {
		t.Fatal("a 4-core laptop keeping 1 took a job needing at least 4")
	}
	if got := explainRefusal(small, Usage{}, job, model.Needs{Cores: 8, MemMB: 1024}, now); !strings.Contains(got, "keeps 1 for interactive use") {
		t.Fatalf("refusal %q", got)
	}
}

func TestInteractiveModeDefaultsOnForLaptopsOnly(t *testing.T) {
	if !(model.Machine{Laptop: true}).InteractiveMode() {
		t.Fatal("a laptop nobody set is not in Interactive mode")
	}
	if (model.Machine{}).InteractiveMode() {
		t.Fatal("a desktop machine nobody set is in Interactive mode")
	}
	if (model.Machine{Laptop: true, Interactive: on(false)}).InteractiveMode() {
		t.Fatal("a laptop someone turned Interactive mode off for is still in it")
	}
	if !(model.Machine{Interactive: on(true)}).InteractiveMode() {
		t.Fatal("a machine someone turned Interactive mode on for isn't in it")
	}
}

func TestPlanLeavesTheInteractiveShareFree(t *testing.T) {
	now := time.Now()
	laptop := model.Machine{Name: "laptop", Cores: 8, MemTotalMB: 32768, MemAvailMB: 30000, Online: true, Laptop: true, Features: []string{"linux"}}
	server := model.Machine{Name: "server", Cores: 8, MemTotalMB: 32768, MemAvailMB: 30000, Online: true, Features: []string{"linux"}}
	j := model.Job{ID: "j1", Kind: "build", State: model.StateQueued, SnapshotRef: "refs/x", Needs: model.Needs{Cores: 4, MemMB: 2048}, CreatedAt: now}
	// Same size, but the laptop keeps 2 cores: the server has more room.
	acts := Plan(Snapshot{Now: now, Machines: []model.Machine{laptop, server}, Queued: []model.Job{j}})
	if len(acts) != 1 || acts[0].Kind != ActionStart || acts[0].Machine != "server" {
		t.Fatalf("placed %+v, want the server", acts)
	}
	// With the server full, the laptop takes only what fits beside its
	// 2 kept cores: 4 of its 6 bookable are reserved, so a 4-core job gets
	// an elastic 2.
	busy := model.Job{ID: "s", Kind: "build", State: model.StateRunning, Machine: "server", Needs: model.Needs{Cores: 8, MemMB: 1024}}
	held := model.Job{ID: "l", Kind: "build", State: model.StateRunning, Machine: "laptop", Needs: model.Needs{Cores: 4, MemMB: 1024}}
	acts = Plan(Snapshot{Now: now, Machines: []model.Machine{laptop, server}, Running: []model.Job{busy, held}, Queued: []model.Job{j}})
	if len(acts) != 1 || acts[0].Machine != "laptop" || acts[0].GrantedCores != 2 {
		t.Fatalf("placed %+v, want 2 cores on the laptop", acts)
	}
}

// Someone set what Interactive mode keeps on a machine: the scheduler books
// around that share, not Takt's 2 cores and 4 GB, and never more than the
// machine can spare.
func TestInteractiveModeKeepsTheShareSetForTheMachine(t *testing.T) {
	now := time.Now()
	job := model.Job{ID: "j", Kind: "build"}
	m := model.Machine{Name: "laptop", Cores: 8, MemTotalMB: 32768, MemAvailMB: 30000, Online: true, Interactive: on(true),
		InteractiveKeepCores: 4, InteractiveKeepMemMB: 8192}
	if c, mem := InteractiveCores(m), InteractiveMem(m); c != 4 || mem != 8192 {
		t.Fatalf("keeps %d cores and %d MB, want 4 and 8192", c, mem)
	}
	// 4 of 8 cores are bookable: a job that needs at least 5 never fits, and 2 more
	// beside 4 reserved overcommit.
	if MachineFitsStatic(m, job, model.Needs{Cores: 10, MemMB: 1024}, now) {
		t.Fatal("a machine keeping 4 of 8 cores took a job needing at least 5")
	}
	if got := explainRefusal(m, Usage{}, job, model.Needs{Cores: 10, MemMB: 1024}, now); !strings.Contains(got, "keeps 4 for interactive use") {
		t.Fatalf("refusal %q doesn't say it keeps 4 cores", got)
	}
	if !overcommits(m, Usage{Cores: 4}, 2) {
		t.Fatal("4+2 cores on a machine that books 4 didn't count as overcommitting")
	}
	// 8 GB stays unbooked, and free.
	if MachineFitsNow(m, Usage{MemMB: 22000}, job, model.Needs{Cores: 1, MemMB: 4096}, now) {
		t.Fatal("it booked into the 8 GB it keeps")
	}
	m.MemAvailMB = 11000
	if MachineFitsNow(m, Usage{}, job, model.Needs{Cores: 1, MemMB: 4096}, now) {
		t.Fatal("with 11 GB free it took a 4 GB job, leaving under the 8 GB it keeps")
	}
	if got := explainRefusal(m, Usage{}, job, model.Needs{Cores: 1, MemMB: 4096}, now); !strings.Contains(got, "plus 8 GB kept for interactive use") {
		t.Fatalf("refusal %q doesn't keep 8 GB free", got)
	}
	// Less than Takt's own share: 1 core and 1 GB leave more for jobs.
	m.MemAvailMB = 30000
	m.InteractiveKeepCores, m.InteractiveKeepMemMB = 1, 1024
	if !MachineFitsNow(m, Usage{Cores: 4, MemMB: 26000}, job, model.Needs{Cores: 3, MemMB: 4096}, now) || overcommits(m, Usage{Cores: 4}, 3) {
		t.Fatal("keeping 1 core and 1 GB, 3 more cores and 4 GB beside 4 and 26 GB didn't fit")
	}

	// Off, it keeps nothing, whatever is set; the share is still known.
	off := m
	off.Interactive = on(false)
	if InteractiveCores(off) != 0 || InteractiveMem(off) != 0 || KeepCores(off) != 1 || KeepMemMB(off) != 1024 {
		t.Fatalf("Interactive off: books %d cores and %d MB, would keep %d and %d", InteractiveCores(off), InteractiveMem(off), KeepCores(off), KeepMemMB(off))
	}
	// A machine that got smaller since: never all its cores, and 1 GB stays for jobs.
	small := model.Machine{Cores: 4, MemTotalMB: 8192, Interactive: on(true), InteractiveKeepCores: 16, InteractiveKeepMemMB: 16384}
	if c, mem := InteractiveCores(small), InteractiveMem(small); c != 3 || mem != 8192-MinKeepMemMB {
		t.Fatalf("a 4-core, 8 GB machine set to keep 16 cores and 16 GB keeps %d and %d MB", c, mem)
	}
}
