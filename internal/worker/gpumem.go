package worker

import (
	"context"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

// GPU memory by job: nvidia-smi lists what each process holds on the
// NVIDIA cards, and a process's cgroup says which job it belongs to. The
// coordinator starts GPU jobs by what a card really has free, and keeps
// each job's peak to forecast its next run.

// gpuAppsEvery is the least time between two readings of the processes'
// GPU memory: the probe runs every second, and this needn't.
const gpuAppsEvery = 3 * time.Second

// gpuApp is one process holding GPU memory.
type gpuApp struct {
	PID   int
	MemMB int
}

// parseGPUApps reads nvidia-smi --query-compute-apps=pid,used_memory
// --format=csv,noheader,nounits: "4151186, 2576" per process, in MiB. A
// process whose memory the driver doesn't say ("[N/A]") is left out.
func parseGPUApps(out string) []gpuApp {
	var apps []gpuApp
	for _, line := range strings.Split(out, "\n") {
		pid, mem, ok := strings.Cut(line, ",")
		if !ok {
			continue
		}
		p, err1 := strconv.Atoi(strings.TrimSpace(pid))
		mb, err2 := strconv.Atoi(strings.TrimSpace(mem))
		if err1 != nil || err2 != nil || p <= 0 || mb < 0 {
			continue
		}
		apps = append(apps, gpuApp{PID: p, MemMB: mb})
	}
	return apps
}

// nvidiaGPUApps asks nvidia-smi for the processes holding GPU memory; ok
// is false when it isn't there or didn't answer. Tests replace it.
var nvidiaGPUApps = func() ([]gpuApp, bool) {
	if _, err := exec.LookPath("nvidia-smi"); err != nil {
		return nil, false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "nvidia-smi", "--query-compute-apps=pid,used_memory", "--format=csv,noheader,nounits").Output()
	if err != nil {
		return nil, false
	}
	return parseGPUApps(string(out)), true
}

var gpuMemLast struct {
	sync.Mutex
	at    time.Time
	byJob map[string]int
	ok    bool
	peaks map[string]gpuPeak
}

type gpuPeak struct {
	mb   int
	seen time.Time
}

// jobsGPUMemHere is the GPU memory each running job's processes hold on
// this machine's NVIDIA cards, by job id, and whether it is measured here
// (Linux with nvidia-smi). It reads at most every gpuAppsEvery, and keeps
// each job's peak for its result.
func jobsGPUMemHere() (map[string]int, bool) {
	if runtime.GOOS != "linux" {
		return nil, false
	}
	return jobsGPUMemAt(time.Now(), "/proc")
}

func jobsGPUMemAt(now time.Time, procRoot string) (map[string]int, bool) {
	gpuMemLast.Lock()
	defer gpuMemLast.Unlock()
	if !gpuMemLast.at.IsZero() && now.Sub(gpuMemLast.at) < gpuAppsEvery {
		return gpuMemLast.byJob, gpuMemLast.ok
	}
	apps, ok := nvidiaGPUApps()
	var byJob map[string]int
	if ok {
		byJob = gpuMemByJob(apps, procRoot)
	}
	gpuMemLast.at, gpuMemLast.byJob, gpuMemLast.ok = now, byJob, ok
	if gpuMemLast.peaks == nil {
		gpuMemLast.peaks = map[string]gpuPeak{}
	}
	for id, mb := range byJob {
		gpuMemLast.peaks[id] = gpuPeak{mb: max(mb, gpuMemLast.peaks[id].mb), seen: now}
	}
	for id, p := range gpuMemLast.peaks {
		if now.Sub(p.seen) > 24*time.Hour {
			delete(gpuMemLast.peaks, id) // a job whose result nobody fetched
		}
	}
	return byJob, ok
}

// gpuPeakMB is the most GPU memory job id's processes held in any reading
// since forgetGPUPeak.
func gpuPeakMB(id string) int {
	gpuMemLast.Lock()
	defer gpuMemLast.Unlock()
	return gpuMemLast.peaks[id].mb
}

// forgetGPUPeak drops job id's peak: a new attempt of it starts from none.
func forgetGPUPeak(id string) {
	gpuMemLast.Lock()
	defer gpuMemLast.Unlock()
	delete(gpuMemLast.peaks, id)
}
