package worker

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"takt.now/takt/internal/model"
	"takt.now/takt/internal/sched"
)

func cgroupV2(root string) bool {
	_, err := os.Stat(filepath.Join(root, "cgroup.controllers"))
	return err == nil
}

// The jobs' budget is one figure, but the jobs sit in two slices with no
// parent of their own in common (containers under the system manager, jobs
// in place and VMs under the worker's user manager). Each slice's ceiling
// is the budget less what the other uses now, so together they can't pass
// it, and either may take all the other leaves.
const (
	budgetEvery   = 5 * time.Second // the least between two changes of a ceiling
	budgetStepMB  = 256             // a ceiling moves only by this much or more
	budgetFloorMB = 1024            // and is never below this
)

var jobsBudget struct {
	sync.Mutex
	at                 time.Time
	containers, here   int
	applied            int
	containersOff, off bool // set-property failed: not tried again this run
}

// budgetCeilings are the two slices' ceilings for a budget, given what
// each uses now.
func budgetCeilings(budgetMB, containersMB, hereMB int) (containers, here int) {
	return max(budgetMB-hereMB, budgetFloorMB), max(budgetMB-containersMB, budgetFloorMB)
}

// RunawayMemFactor is how many times its size a job may use where the
// jobs share one kernel-held budget: its own limit only stops a runaway,
// and the budget, not the limit, is what keeps the machine safe.
const RunawayMemFactor = 3

// jobMemLimitMB is the memory limit a job of memMB runs under: its size,
// unless the kernel holds the slice it runs in (the containers' for a
// container job, else takt-jobs.slice) to the jobs' budget.
func jobMemLimitMB(memMB int, container bool) int {
	if testing.Testing() {
		return memMB
	}
	return memLimitUnder(cgroupRoot, memMB, container)
}

func memLimitUnder(root string, memMB int, container bool) int {
	if !cgroupV2(root) {
		return memMB
	}
	for _, d := range jobPressureDirs(root) {
		here := strings.Contains(d, string(filepath.Separator)+"takt-jobs.slice")
		if here == container || !strings.HasSuffix(d, ".slice") {
			continue
		}
		b, err := os.ReadFile(filepath.Join(d, "memory.high"))
		if err != nil {
			continue
		}
		if v := strings.TrimSpace(string(b)); v != "" && v != "max" {
			return memMB * RunawayMemFactor
		}
	}
	return memMB
}

// applyJobsBudget keeps the kernel's ceiling on the jobs' memory (the
// slices' MemoryHigh) in step with m's budget, and returns the budget the
// ceilings stand for (0: none). Above the ceiling the kernel takes memory
// back from the jobs and slows them, never the person's programs or the
// agent sessions, which sit outside both slices.
func applyJobsBudget(m model.Machine, containersMB, hereMB int) int {
	if testing.Testing() || !m.MemMeasured || m.MemAvailMB <= 0 {
		return 0
	}
	budget := sched.JobsBudgetMB(m)
	containers, here := budgetCeilings(budget, containersMB, hereMB)
	jobsBudget.Lock()
	defer jobsBudget.Unlock()
	now := time.Now()
	if now.Sub(jobsBudget.at) < budgetEvery {
		return jobsBudget.applied
	}
	moved := func(was, is int) bool { return was == 0 || is-was >= budgetStepMB || was-is >= budgetStepMB }
	if !moved(jobsBudget.containers, containers) && !moved(jobsBudget.here, here) {
		return jobsBudget.applied
	}
	jobsBudget.at = now
	set := func(off *bool, mb int, args ...string) bool {
		if *off {
			return false
		}
		args = append(args, fmt.Sprintf("MemoryHigh=%dM", mb))
		if out, err := exec.Command("systemctl", args...).CombinedOutput(); err != nil {
			fmt.Fprintf(os.Stderr, "takt: the jobs' memory ceiling (%s): %v: %s\n", args[len(args)-2], err, out)
			*off = true
			return false
		}
		return true
	}
	okC := containersSliceInstalled() && set(&jobsBudget.containersOff, containers, "--no-ask-password", "set-property", "--runtime", ContainersSlice)
	okH := hasSystemdUser() && set(&jobsBudget.off, here, "--user", "set-property", "--runtime", "takt-jobs.slice")
	if okC {
		jobsBudget.containers = containers
	}
	if okH {
		jobsBudget.here = here
	}
	if okC || okH {
		jobsBudget.applied = budget
	}
	return jobsBudget.applied
}
