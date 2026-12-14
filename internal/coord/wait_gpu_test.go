package coord

import (
	"testing"

	"takt.now/takt/internal/model"
	"takt.now/takt/internal/sched"
)

// A wait for a measured card's GPU memory reads as one for GPU memory, not
// for the machine's memory, in the queue's one sentence.
func TestAWaitForMeasuredGPUMemoryIsWordedAsGPU(t *testing.T) {
	n := model.Needs{Cores: 1, MemMB: 1024}
	for _, state := range []string{
		"2.0 GB of 23 GB GPU memory free",
		"0 of 23 GB GPU memory free, after 3 GB kept for jobs still loading",
		"GPU VRAM full",
	} {
		r := sched.Refusal{State: state, Need: "about 4 GB, as its past runs", Busy: true}
		if got := oneMachineSentence("box", r, n); got != "Waits for GPU memory on box" {
			t.Errorf("%q: %q", state, got)
		}
	}
	if got := oneMachineSentence("box", sched.Refusal{State: "8 GB memory free right now", Need: "3 GB", Busy: true}, n); got != "Waits for 1 GB of memory on box" {
		t.Errorf("a wait for memory reads %q", got)
	}
}
