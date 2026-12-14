package sched

import (
	"strings"
	"testing"
	"time"

	"takt.now/takt/internal/model"
)

// gpuBox is a Linux machine with one 24 GB NVIDIA card, usedMB of it in
// use, whose worker measures GPU memory when measured.
func gpuBox(usedMB int, measured bool, byJob map[string]int) model.Machine {
	return model.Machine{Name: "box", OS: "linux", Online: true, Cores: 24, MemTotalMB: 96000, MemAvailMB: 80000,
		Features: []string{"linux", "cuda", "vulkan"}, GPUMemMeasured: measured, JobsGPUMemMB: byJob,
		GPUs: []model.GPU{{Vendor: "nvidia", Model: "gpu", Driver: "nvidia", MemMB: 24000, MemUsedMB: usedMB, Caps: []string{"cuda", "vulkan"}}}}
}

func gpuJob(id string, gpuMB int, age time.Duration, now time.Time) model.Job {
	return model.Job{ID: id, Kind: id, State: model.StateQueued, Priority: model.PriorityCheck, CreatedAt: now.Add(-age), Here: true, Machine: "box",
		Needs: model.Needs{Cores: 1, MemMB: 1024, GPUMemMB: gpuMB, Features: []string{"vulkan"}}}
}

func startedIn(snap Snapshot) map[string]bool {
	out := map[string]bool{}
	for _, a := range Plan(snap) {
		if a.Kind == ActionStart {
			out[a.JobID] = true
		}
	}
	return out
}

// A job's GPU forecast: what it asked, else its own runs' median, else its
// project's similar jobs', else the default; none for a job without a GPU.
func TestGPUForecast(t *testing.T) {
	hist := map[string]model.HistoryStats{
		"a": {Kind: "render", Project: "film", Family: "render +vulkan", P50GPUMemMB: 3000},
		"b": {Kind: "render shot 1", Project: "film", Family: "shot +vulkan", P50GPUMemMB: 5000},
	}
	feat := []string{"vulkan"}
	for _, c := range []struct {
		name  string
		j     model.Job
		want  int
		guess bool
	}{
		{"asked", model.Job{Kind: "render", Project: "film", Needs: model.Needs{GPUMemMB: 8000, Features: feat}}, 8000, false},
		{"its own runs", model.Job{Kind: "render", Project: "film", Needs: model.Needs{Features: feat}}, 3000, false},
		{"similar jobs", model.Job{Kind: "render shot 2", Project: "film", Family: "shot +vulkan", Needs: model.Needs{Features: feat}}, 5000, false},
		{"no runs", model.Job{Kind: "new", Project: "film", Family: "new +vulkan", Needs: model.Needs{Features: feat}}, DefaultGPUMemMB, true},
		{"no GPU asked", model.Job{Kind: "render", Project: "film"}, 0, false},
	} {
		n := EffectiveNeeds(c.j, hist)
		if n.GPUForecastMB != c.want || n.GPUForecastGuess != c.guess {
			t.Errorf("%s: forecast %d (guess %v), want %d (guess %v)", c.name, n.GPUForecastMB, n.GPUForecastGuess, c.want, c.guess)
		}
	}
}

// On a measured card, a job that passed no --gpu-mem waits when what the
// card really has free is less than its forecast, and says what it has.
func TestAJobWithoutGPUMemWaitsForRealFreeGPUMemory(t *testing.T) {
	now := time.Now()
	hist := map[string]model.HistoryStats{"k": {Kind: "render", P50GPUMemMB: 3000}}
	j := gpuJob("render", 0, time.Second, now)
	// 20.9 GB in use by Takt's jobs, long running: 3.1 GB free, less 1 GB headroom.
	var running []model.Job
	byJob := map[string]int{}
	for _, id := range []string{"a", "b", "c", "d", "e"} {
		r := gpuJob(id, 0, 2*time.Hour, now)
		r.State, r.StartedAt = model.StateRunning, now.Add(-time.Hour)
		running = append(running, r)
		byJob[id] = 2600
	}
	m := gpuBox(20900, true, byJob)
	snap := Snapshot{Now: now, Machines: []model.Machine{m}, Running: running, Queued: []model.Job{j}, History: hist}
	if got := startedIn(snap); got["render"] {
		t.Fatal("started a GPU job on a card with less free than it is expected to take")
	}
	u := UsageOf(snap.Machines, running, hist, now)["box"]
	r := Refuse(m, u, j, EffectiveNeeds(j, hist), now)
	if want := "2.0 GB of 23 GB GPU memory free, needs about 2.9 GB, as its past runs"; !r.Busy || r.String() != want {
		t.Fatalf("refusal %q (busy %v), want %q", r.String(), r.Busy, want)
	}
	// With room it starts.
	snap.Machines = []model.Machine{gpuBox(15000, true, byJob)}
	if got := startedIn(snap); !got["render"] {
		t.Fatal("did not start a GPU job on a card with room for it")
	}
	// A first run is forecast at the default, and says how to say otherwise.
	first := gpuJob("first", 0, time.Second, now)
	r = Refuse(m, u, first, EffectiveNeeds(first, hist), now)
	if !strings.Contains(r.Need, "about 4 GB") || !strings.Contains(r.Need, "--gpu-mem") {
		t.Fatalf("a first run's need reads %q", r.Need)
	}
}

// GPU memory held by a process that is no job of Takt's (a model server)
// counts: nothing reserved it, and the card is as full.
func TestGPUMemoryHeldOutsideTaktCounts(t *testing.T) {
	now := time.Now()
	j := gpuJob("big", 8000, time.Second, now)
	snap := Snapshot{Now: now, Machines: []model.Machine{gpuBox(18000, true, nil)}, Queued: []model.Job{j}}
	if got := startedIn(snap); got["big"] {
		t.Fatal("started an 8 GB GPU job on a card with 6 GB free")
	}
	snap.Machines = []model.Machine{gpuBox(7700, true, nil)}
	if got := startedIn(snap); !got["big"] {
		t.Fatal("did not start an 8 GB GPU job beside 7.7 GB held by something else")
	}
}

// A job that started a moment ago hasn't taken its GPU memory yet: room is
// kept for the rest of its forecast, until it is no longer young.
func TestRoomIsKeptForAYoungGPUJobsForecast(t *testing.T) {
	now := time.Now()
	young := gpuJob("young", 16000, time.Hour, now)
	young.State, young.StartedAt = model.StateRunning, now.Add(-time.Minute)
	j := gpuJob("next", 8000, time.Second, now)
	// The young job holds 1 GB of its 16 so far: 23 GB look free.
	m := gpuBox(1000, true, map[string]int{"young": 1000})
	snap := Snapshot{Now: now, Machines: []model.Machine{m}, Running: []model.Job{young}, Queued: []model.Job{j}}
	if got := startedIn(snap); got["next"] {
		t.Fatal("started a job in the GPU memory a young job is still to take")
	}
	u := UsageOf(snap.Machines, snap.Running, nil, now)["box"]
	if u.GPUCushionMB != 15000 {
		t.Fatalf("cushion %d, want the 15000 the young job has yet to take", u.GPUCushionMB)
	}
	if r := Refuse(m, u, j, EffectiveNeeds(j, nil), now); !strings.Contains(r.State, "kept for jobs still loading") {
		t.Fatalf("refusal %q doesn't say room is kept for a job still loading", r.State)
	}
	// Once it is no longer young it counts for what it holds.
	young.StartedAt = now.Add(-GPUYoungFor - time.Second)
	snap.Running = []model.Job{young}
	if got := startedIn(snap); !got["next"] {
		t.Fatal("kept room for a job that had long started")
	}
	// Two jobs placed in one round: the second sees the first's forecast.
	a, b := gpuJob("a", 14000, 2*time.Second, now), gpuJob("b", 14000, time.Second, now)
	got := startedIn(Snapshot{Now: now, Machines: []model.Machine{gpuBox(0, true, nil)}, Queued: []model.Job{a, b}})
	if !got["a"] || got["b"] {
		t.Fatalf("started %v: want only the first of two jobs that don't both fit", got)
	}
}

// A job that has waited a minute for GPU memory keeps the jobs behind it
// from taking any on a measured card, those without --gpu-mem included.
func TestAWaitingGPUJobHoldsAMeasuredCard(t *testing.T) {
	now := time.Now()
	hist := map[string]model.HistoryStats{"k": {Kind: "small", P50GPUMemMB: 2000}}
	m := gpuBox(14000, true, nil) // 9 GB free after headroom
	big := gpuJob("big", 12000, 5*time.Minute, now)
	big.Priority = model.PriorityShip
	small := gpuJob("small", 0, time.Minute, now) // forecast 2 GB: it would fit
	plain := gpuJob("plain", 0, time.Minute, now)
	plain.Needs.Features = nil
	snap := Snapshot{Now: now, Machines: []model.Machine{m}, Queued: []model.Job{big, small, plain}, History: hist}
	if got := startedIn(snap); got["big"] || got["small"] || !got["plain"] {
		t.Fatalf("started %v: want only the job that uses no GPU", got)
	}
	// A job that only just arrived holds nothing yet.
	big.CreatedAt = now.Add(-5 * time.Second)
	snap.Queued = []model.Job{big, small}
	if got := startedIn(snap); !got["small"] {
		t.Fatalf("started %v: a job that just arrived held the GPU", got)
	}
}

// A machine that doesn't measure GPU memory goes by reservations as before:
// a job without --gpu-mem counts for none, and a full card says VRAM full.
func TestUnmeasuredGPUMemoryIsReservedAsBefore(t *testing.T) {
	now := time.Now()
	running := gpuJob("r", 20000, 2*time.Hour, now)
	running.State, running.StartedAt = model.StateRunning, now.Add(-time.Hour)
	m := gpuBox(23900, false, nil)
	noAsk := gpuJob("noask", 0, time.Second, now)
	asks := gpuJob("asks", 8000, time.Second, now)
	fits := gpuJob("fits", 4000, time.Second, now)
	snap := Snapshot{Now: now, Machines: []model.Machine{m}, Running: []model.Job{running}, Queued: []model.Job{noAsk, asks, fits}}
	got := startedIn(snap)
	if !got["noask"] || got["asks"] || !got["fits"] {
		t.Fatalf("started %v: want the job without --gpu-mem and the one whose reservation fits", got)
	}
	u := UsageOf(snap.Machines, snap.Running, nil, now)["box"]
	if r := Refuse(m, u, asks, EffectiveNeeds(asks, nil), now); r.String() != "GPU VRAM full" {
		t.Fatalf("refusal %q, want the wording from before", r.String())
	}
	// A card that isn't NVIDIA's on a machine that measures: reserved too.
	amd := gpuBox(23900, true, nil)
	amd.GPUs[0].Vendor = "amd"
	snap.Machines = []model.Machine{amd}
	if got := startedIn(snap); !got["noask"] || got["asks"] {
		t.Fatalf("on a card that isn't measured, started %v", got)
	}
}

// A job that asks for a capability no card with memory of its own offers
// (vaapi on an integrated GPU) takes nothing from the measured card.
func TestAJobOnAnotherCardKeepsNoRoomOnTheMeasuredOne(t *testing.T) {
	now := time.Now()
	m := gpuBox(0, true, nil)
	m.Features = append(m.Features, "vaapi")
	m.GPUs = append(m.GPUs, model.GPU{Vendor: "intel", Model: "igpu", Shared: true, Caps: []string{"vaapi"}})
	enc := gpuJob("enc", 0, time.Hour, now)
	enc.Needs.Features = []string{"vaapi"}
	enc.State, enc.StartedAt = model.StateRunning, now.Add(-time.Minute)
	if u := UsageOf([]model.Machine{m}, []model.Job{enc}, nil, now)["box"]; u.GPUCushionMB != 0 {
		t.Fatalf("cushion %d for a job on the integrated GPU, want none", u.GPUCushionMB)
	}
}

// A forecast bigger than the card is cut to what the card can give, so a
// job alone on it starts.
func TestAForecastNeverExceedsTheCard(t *testing.T) {
	now := time.Now()
	m := gpuBox(0, true, nil)
	m.GPUs[0].MemMB = 4096
	j := gpuJob("first", 0, time.Second, now) // the 4 GB default, on a 4 GB card
	if got := startedIn(Snapshot{Now: now, Machines: []model.Machine{m}, Queued: []model.Job{j}}); !got["first"] {
		t.Fatal("a job alone on a small card did not start")
	}
}
