package sched

import (
	"fmt"
	"slices"
	"sort"
	"time"

	"takt.now/takt/internal/model"
)

// GPUCapMissing says why m doesn't offer the GPU capability c when there is
// something to do about it here: an NVIDIA card whose Docker has no NVIDIA
// runtime yet (its readiness note has the command). It is "" when m simply
// has no GPU that can do c, or c isn't a GPU capability.
func GPUCapMissing(m model.Machine, c string) string {
	c = model.GPUCapability(c)
	if c != "cuda" && c != "nvenc" {
		return ""
	}
	if m.OS != "linux" || (m.Docker != nil && m.Docker.GPU) {
		return ""
	}
	for _, g := range m.GPUs {
		if g.Vendor == "nvidia" {
			return fmt.Sprintf("%s's Docker can't use its GPU yet (see the note on %s)", m.Name, m.Name)
		}
	}
	return ""
}

// GPUCapWait words why a job asking for a GPU capability waits when no
// machine offers it: "needs vaapi: no machine has it", or the fix one
// machine needs first. ok is false when some machine has every GPU
// capability the job asks for, so the reason lies elsewhere.
func GPUCapWait(machines []model.Machine, features []string) (string, bool) {
	for _, f := range features {
		c := model.GPUCapability(f)
		if !model.IsGPUCapability(c) {
			continue
		}
		has := false
		for _, m := range machines {
			if m.HasFeature(c) {
				has = true
				break
			}
		}
		if has {
			continue
		}
		for _, m := range machines {
			if why := GPUCapMissing(m, c); why != "" {
				return "needs " + c + ": " + why, true
			}
		}
		return "needs " + c + ": no machine has it", true
	}
	return "", false
}

// GPU memory can't be taken back from a job: a job that asks a full card
// for more fails, or worse, goes on and writes garbage. So where a card's
// memory is measured (model.Machine.GPUMemMeasured, NVIDIA), a job that
// uses a GPU starts by what the card really has free, whoever holds the
// rest, and what the job is expected to take (its forecast).
const (
	// DefaultGPUMemMB is the forecast for a job that asks for a GPU
	// capability without --gpu-mem and has no runs to go by, its own or its
	// project's similar jobs': a browser or a renderer on a GPU holds 2 to
	// 3.5 GB, and a job that loads a model says --gpu-mem.
	DefaultGPUMemMB = 4096
	// MinGPUForecastMB is the least a forecast from history goes to: a GPU
	// context alone holds a few hundred MB.
	MinGPUForecastMB = 256
	// GPUYoungFor is how long a running job counts for its whole forecast,
	// whatever it holds so far: it may still pull or build its image and
	// load its model before it takes its GPU memory. After that it counts
	// for what it really holds.
	GPUYoungFor = 10 * time.Minute
)

// GPUHeadroomMB is the memory of a card of totalMB that Takt leaves free:
// a twentieth, between 256 MB and 1 GB, for what a forecast misses.
func GPUHeadroomMB(totalMB int) int {
	return min(max(totalMB/20, 256), 1024)
}

// asksGPUCap says whether features name a GPU capability.
func asksGPUCap(features []string) bool {
	return slices.ContainsFunc(features, func(f string) bool { return model.IsGPUCapability(model.GPUCapability(f)) })
}

// gpuForecastMB is the GPU memory j is expected to take, 0 when it asks
// for no GPU: what it asked (--gpu-mem); else, for a job that asks for a
// GPU capability, the median peak of its own runs; else what its project's
// similar jobs used (the 75th percentile of their medians, as
// similarOrdinaryMemMB); else DefaultGPUMemMB, which guess says.
func gpuForecastMB(j model.Job, history map[string]model.HistoryStats) (mb int, guess bool) {
	if j.Needs.GPUMemMB > 0 {
		return j.Needs.GPUMemMB, false
	}
	if !asksGPUCap(j.Needs.Features) {
		return 0, false
	}
	own := 0
	var similar []float64
	for _, h := range history {
		if h.P50GPUMemMB <= 0 || (j.Project != "" && h.Project != "" && h.Project != j.Project) {
			continue
		}
		switch {
		case j.Kind != "" && h.Kind == j.Kind:
			own = max(own, h.P50GPUMemMB)
		case j.Family != "" && j.Project != "" && h.Family == j.Family && h.Project == j.Project:
			similar = append(similar, float64(h.P50GPUMemMB))
		}
	}
	if own > 0 {
		return max(own, MinGPUForecastMB), false
	}
	if len(similar) > 0 {
		sort.Float64s(similar)
		return max(int(percentile(similar, 0.75)), MinGPUForecastMB), false
	}
	return DefaultGPUMemMB, true
}

// gpuNeedMB is the GPU memory a job sized n is expected to take.
func gpuNeedMB(n model.Needs) int {
	return max(n.GPUForecastMB, n.GPUMemMB)
}

// measuredGPUCards are the cards of m a job sized n would use (those with
// a GPU capability it asks for, or every card for a bare --gpu-mem) when
// their memory is measured: m's worker measures it and each of them is an
// NVIDIA card with memory of its own. nil when any of them isn't, or there
// is none: the job then goes by what jobs reserved with --gpu-mem.
func measuredGPUCards(m model.Machine, n model.Needs) []model.GPU {
	if !m.GPUMemMeasured {
		return nil
	}
	var want []string
	for _, f := range n.Features {
		if f = model.GPUCapability(f); model.IsGPUCapability(f) {
			want = append(want, f)
		}
	}
	var cards []model.GPU
	for _, g := range m.GPUs {
		if g.MemMB <= 0 || (len(want) > 0 && !g.HasAnyCap(want...)) {
			continue
		}
		if g.Vendor != "nvidia" {
			return nil
		}
		cards = append(cards, g)
	}
	return cards
}

// gpuMeasuredNeedMB is the GPU memory a job sized n is expected to take
// on m's measured cards, 0 when the cards it would use aren't measured.
func gpuMeasuredNeedMB(m model.Machine, n model.Needs) int {
	if measuredGPUCards(m, n) == nil {
		return 0
	}
	return gpuNeedMB(n)
}

// gpuAskMB is the GPU memory a job sized n counts for on m: its forecast
// where the cards it would use are measured, else what it reserved.
func gpuAskMB(m model.Machine, n model.Needs) int {
	if measuredGPUCards(m, n) != nil {
		return gpuNeedMB(n)
	}
	return n.GPUMemMB
}

func gpuRoomMB(g model.GPU, u Usage) int {
	return g.MemMB - g.MemUsedMB - GPUHeadroomMB(g.MemMB) - u.GPUCushionMB
}

// GPUCapacity uses the same headroom and loading allowance as refuseGPU.
// A measured job must fit one card. Never add those cards' free space.
func GPUCapacity(m model.Machine, u Usage) []model.VRAMBar {
	var bars []model.VRAMBar
	unmeasured := false
	for _, g := range m.GPUs {
		if g.Shared || g.MemMB <= 0 {
			continue
		}
		if !m.GPUMemMeasured || g.Vendor != "nvidia" {
			unmeasured = true
			continue
		}
		used := min(max(g.MemUsedMB, 0), g.MemMB)
		bars = append(bars, model.VRAMBar{Name: g.Model, TotalMB: g.MemMB, UsedMB: used,
			HeldMB: max(0, g.MemMB-used-max(0, gpuRoomMB(g, u)))})
	}
	if unmeasured {
		// The fallback compares reservations against the entire eligible
		// pool. There is no per-card attribution for those reservations.
		bars = append(bars, model.VRAMBar{Name: "GPU reservations", TotalMB: m.TotalGPUMemMB(), UsedMB: u.GPUMemMB, Reserved: true})
	}
	return bars
}

// refuseGPU says why m's GPU memory has no room for a job sized n now.
func refuseGPU(m model.Machine, u Usage, n model.Needs) Refusal {
	cards := measuredGPUCards(m, n)
	if cards == nil {
		if n.GPUMemMB > 0 && m.TotalGPUMemMB(n.Features...)-u.GPUMemMB < n.GPUMemMB {
			return Refusal{State: "GPU VRAM full", Busy: true}
		}
		return Refusal{}
	}
	need := gpuNeedMB(n)
	if need <= 0 {
		return Refusal{}
	}
	// The card with the most room: what it has, less what is in use on it
	// (Takt's or not) and the headroom, less what the jobs that started a
	// moment ago are still to take. A forecast is never more than a card
	// can give, so a job alone on it starts.
	best, room := cards[0], 0
	for i, g := range cards {
		if r := gpuRoomMB(g, u); i == 0 || r > room {
			best, room = g, r
		}
	}
	asked := need
	need = min(need, best.MemMB-GPUHeadroomMB(best.MemMB))
	if room >= need {
		return Refusal{}
	}
	state := fmtOf(max(room, 0), best.MemMB) + " GPU memory free"
	if u.GPUCushionMB > 0 {
		state += ", after " + fmtGB(u.GPUCushionMB) + " kept for jobs still loading"
	}
	needs := fmtGB(asked)
	switch {
	case n.GPUMemMB > 0:
	case n.GPUForecastGuess:
		needs = "about " + needs + ", Takt's guess for a first run, or what --gpu-mem says"
	default:
		needs = "about " + needs + ", as its past runs"
	}
	return Refusal{State: state, Need: needs, Busy: true}
}
