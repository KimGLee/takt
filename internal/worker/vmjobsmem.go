//go:build !windows

package worker

import (
	"context"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

// On a Mac, container jobs run in a Linux VM whose cgroups the worker
// can't read, so Docker is asked what each job's container uses. docker
// stats takes a second or two, far longer than a probe may: one reader
// keeps the last answer fresh while probes ask for it.

const (
	vmStatsEvery = 5 * time.Second
	// vmStatsStale: an answer older than this is no measure at all.
	vmStatsStale = 30 * time.Second
)

var vmStats struct {
	sync.Mutex
	running bool
	asked   time.Time
	at      time.Time
	byJob   map[string]int
	cores   map[string]float64
}

// vmJobsMemory is each container job's memory in the Docker VM, by job id;
// ok is false where there is no such VM, or no fresh answer yet.
func vmJobsMemory() (map[string]int, map[string]float64, bool) {
	if runtime.GOOS != "darwin" {
		return nil, nil, false
	}
	vmStats.Lock()
	defer vmStats.Unlock()
	vmStats.asked = time.Now()
	if !vmStats.running {
		vmStats.running = true
		go readVMStats()
	}
	if time.Since(vmStats.at) > vmStatsStale {
		return nil, nil, false
	}
	return vmStats.byJob, vmStats.cores, true
}

// readVMStats reads docker stats while probes keep asking, and stops once
// none has for a while.
func readVMStats() {
	for {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		out, err := docker(ctx, "stats", "--no-stream", "--format", "{{.Name}}\t{{.MemUsage}}\t{{.CPUPerc}}")
		cancel()
		vmStats.Lock()
		if err == nil {
			vmStats.byJob, vmStats.cores = parseDockerStats(out)
			vmStats.at = time.Now()
		}
		idle := time.Since(vmStats.asked) > vmStatsStale
		if idle {
			vmStats.running = false
		}
		vmStats.Unlock()
		if idle {
			return
		}
		time.Sleep(vmStatsEvery)
	}
}

// parseDockerStats reads "name<TAB>1.5GiB / 7.6GiB<TAB>212.5%" lines into
// each job's own container's memory in MB and CPU in cores. Sidecars and
// other containers are left out, as a job's cgroup measure leaves them
// out on Linux.
func parseDockerStats(out string) (map[string]int, map[string]float64) {
	byJob, cores := map[string]int{}, map[string]float64{}
	for _, line := range strings.Split(out, "\n") {
		f := strings.Split(strings.TrimSpace(line), "\t")
		if len(f) < 2 {
			continue
		}
		m := jobContainerName.FindStringSubmatch(f[0])
		if m == nil {
			continue
		}
		used, _, _ := strings.Cut(f[1], "/")
		if mb := parseMemSize(strings.TrimSpace(used)); mb > 0 {
			byJob[m[1]] = mb
		}
		if len(f) > 2 {
			if pct, err := strconv.ParseFloat(strings.TrimSuffix(strings.TrimSpace(f[2]), "%"), 64); err == nil {
				cores[m[1]] = float64(int(pct/10+0.5)) / 10
			}
		}
	}
	return byJob, cores
}

// parseMemSize reads Docker's "512MiB", "1.5GiB", "900kB" as MB.
func parseMemSize(s string) int {
	i := 0
	for i < len(s) && (s[i] == '.' || s[i] >= '0' && s[i] <= '9') {
		i++
	}
	v, err := strconv.ParseFloat(s[:i], 64)
	if err != nil {
		return 0
	}
	switch strings.ToLower(strings.TrimSpace(s[i:])) {
	case "b":
		v /= 1 << 20
	case "kib", "kb":
		v /= 1024
	case "mib", "mb":
	case "gib", "gb":
		v *= 1024
	case "tib", "tb":
		v *= 1024 * 1024
	default:
		return 0
	}
	return int(v + 0.5)
}
