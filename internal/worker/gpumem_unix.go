//go:build !windows

package worker

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// dockerCgroupScope is a container's cgroup under Docker's systemd driver,
// and dockerCgroupID one under its cgroupfs driver (/docker/<id>).
var (
	dockerCgroupScope = regexp.MustCompile(`^docker-([0-9a-f]+)\.scope$`)
	dockerCgroupID    = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

// gpuMemByJob sums apps' GPU memory by the job each process belongs to.
// Processes that are no job's (a desktop, a model server) are left out:
// the card's own figure counts them.
func gpuMemByJob(apps []gpuApp, procRoot string) map[string]int {
	var out map[string]int
	for _, a := range apps {
		job := jobOfPID(procRoot, a.PID)
		if job == "" {
			continue
		}
		if out == nil {
			out = map[string]int{}
		}
		out[job] += a.MemMB
	}
	return out
}

// jobOfPID is the id of the job process pid runs in, by its cgroup: a job
// in place is the scope takt-<job>-r<attempt>.scope, a container job the
// container named takt-<job>-r<attempt>. "" when it is no job's.
func jobOfPID(procRoot string, pid int) string {
	data, err := os.ReadFile(filepath.Join(procRoot, strconv.Itoa(pid), "cgroup"))
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(data), "\n") {
		// "0::/takt.slice/takt-containers.slice/docker-<id>.scope"
		parts := strings.SplitN(line, ":", 3)
		if len(parts) != 3 {
			continue
		}
		elems := strings.Split(parts[2], "/")
		for i, e := range elems {
			if m := jobScopeName.FindStringSubmatch(e); m != nil {
				return m[1]
			}
			cid := ""
			if m := dockerCgroupScope.FindStringSubmatch(e); m != nil {
				cid = m[1]
			} else if i > 0 && elems[i-1] == "docker" && dockerCgroupID.MatchString(e) {
				cid = e
			}
			if cid != "" {
				job, _ := containerJob(cid)
				return job
			}
		}
	}
	return ""
}
