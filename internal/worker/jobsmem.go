//go:build !windows

package worker

import (
	"context"
	"math"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

// A job runs under a runner process of its own (worker run-detached), so
// the worker that reports this machine finds the jobs' cgroups itself, by
// name: a job in place is the scope takt-<job>-r<attempt>.scope, and a
// container job's own container is named takt-<job>-r<attempt> (asked of
// Docker once per container).
var (
	jobScopeName     = regexp.MustCompile(`^takt-(.+)-r\d+\.scope$`)
	jobContainerName = regexp.MustCompile(`^/?takt-(.+)-r\d+$`)
	containerJobs    sync.Map // container id → its job's id, "" when it isn't a job's own container
)

// dockerContainerName asks Docker for a container's name; tests replace it.
var dockerContainerName = func(id string) (string, bool) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "docker", "inspect", "--format", "{{.Name}}", id).Output()
	if err != nil {
		return "", false
	}
	return strings.TrimSpace(string(out)), true
}

// containerJob is the id of the job whose own container cid is, "" when it
// is no job's (a sidecar, someone else's). ok is false when Docker didn't
// say: it is asked again next time.
func containerJob(cid string) (job string, ok bool) {
	if id, known := containerJobs.Load(cid); known {
		return id.(string), true
	}
	name, ok := dockerContainerName(cid)
	if !ok {
		return "", false
	}
	if m := jobContainerName.FindStringSubmatch(name); m != nil {
		job = m[1]
	}
	containerJobs.Store(cid, job)
	return job, true
}

// jobCgroupsByName are the cgroups of the jobs running here, by job id.
func jobCgroupsByName(root string) map[string][]string {
	out := map[string][]string{}
	scopes, _ := filepath.Glob(filepath.Join(root, "user.slice", "user-*.slice", "user@*.service", "takt.slice", "takt-jobs.slice", "takt-*.scope"))
	for _, d := range scopes {
		if m := jobScopeName.FindStringSubmatch(filepath.Base(d)); m != nil {
			out[m[1]] = append(out[m[1]], d)
		}
	}
	var containers []string
	for _, pat := range []string{
		filepath.Join(root, "takt.slice", ContainersSlice, "docker-*.scope"),
		filepath.Join(root, "takt.slice", ContainersSlice, "*", "docker-*.scope"),
		filepath.Join(root, ContainersSlice, "docker-*.scope"),
		filepath.Join(root, "system.slice", "docker-*.scope"),
	} {
		found, _ := filepath.Glob(pat)
		containers = append(containers, found...)
	}
	for _, d := range containers {
		cid := strings.TrimSuffix(strings.TrimPrefix(filepath.Base(d), "docker-"), ".scope")
		if job, ok := containerJob(cid); ok && job != "" {
			out[job] = append(out[job], d)
		}
	}
	return out
}

// jobsMemory is what Takt's jobs use here, read from their cgroups: each
// running job's working set by id, the container jobs' together, the jobs
// in place and VMs' together, and whether there is a cgroup v2 tree to
// read at all (Linux). The slices' figures hold everything in them,
// sidecars and build containers included; a job whose cgroup sits outside
// both (Docker's cgroupfs driver) counts with the containers.
func jobsMemory(root string) (byJob map[string]int, containersMB, hereMB int, ok bool) {
	if !cgroupV2(root) {
		return nil, 0, 0, false
	}
	for id, dirs := range jobCgroupsByName(root) {
		mb := 0
		for _, d := range dirs {
			mb += cgroupWorkingSetMB(d)
		}
		if mb > 0 {
			if byJob == nil {
				byJob = map[string]int{}
			}
			byJob[id] = mb
		}
	}
	dirs := jobPressureDirs(root)
	for _, d := range dirs {
		nested := false
		for _, other := range dirs {
			if other != d && strings.HasPrefix(d, other+"/") {
				nested = true
				break
			}
		}
		if nested {
			continue
		}
		if strings.Contains(d, string(filepath.Separator)+"takt-jobs.slice") {
			hereMB += cgroupWorkingSetMB(d)
		} else {
			containersMB += cgroupWorkingSetMB(d)
		}
	}
	return byJob, containersMB, hereMB, true
}

func jobsMemoryHere() (map[string]int, int, int, bool) { return jobsMemory(cgroupRoot) }

// jobsCPUEvery is the least time between two readings of the jobs' CPU
// counters: a shorter stretch gives a figure that jumps about.
const jobsCPUEvery = 3 * time.Second

var jobsCPULast struct {
	sync.Mutex
	at    time.Time
	usec  map[string]int64
	cores map[string]float64
}

// jobsCPU is each running job's CPU use in cores, by id, from its
// cgroups' CPU counters since the reading before; nil until there are two.
func jobsCPU(root string, now time.Time) map[string]float64 {
	if !cgroupV2(root) {
		return nil
	}
	jobsCPULast.Lock()
	defer jobsCPULast.Unlock()
	if !jobsCPULast.at.IsZero() && now.Sub(jobsCPULast.at) < jobsCPUEvery {
		return jobsCPULast.cores
	}
	usec := map[string]int64{}
	for id, dirs := range jobCgroupsByName(root) {
		for _, d := range dirs {
			usec[id] += readCPUStatUsec(filepath.Join(d, "cpu.stat"))
		}
	}
	var cores map[string]float64
	if sec := now.Sub(jobsCPULast.at).Seconds(); !jobsCPULast.at.IsZero() && sec > 0 {
		cores = map[string]float64{}
		for id, u := range usec {
			if was, ok := jobsCPULast.usec[id]; ok && u >= was {
				cores[id] = math.Round(float64(u-was)/1e6/sec*10) / 10
			}
		}
	}
	jobsCPULast.at, jobsCPULast.usec, jobsCPULast.cores = now, usec, cores
	return cores
}

func jobsCPUHere() map[string]float64 { return jobsCPU(cgroupRoot, time.Now()) }
