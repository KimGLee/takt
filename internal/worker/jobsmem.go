//go:build !windows

package worker

import (
	"path/filepath"
	"strings"
)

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
	runningJobCgroups.Range(func(k, v any) bool {
		id, _ := v.(string)
		if id == "" {
			return true
		}
		if mb := cgroupWorkingSetMB(k.(string)); mb > 0 {
			if byJob == nil {
				byJob = map[string]int{}
			}
			byJob[id] += mb
		}
		return true
	})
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
