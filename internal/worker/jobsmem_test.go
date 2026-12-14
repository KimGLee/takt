//go:build linux

package worker

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"
)

func writeCgroup(t *testing.T, dir string, currentMB, inactiveFileMB int) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	mb := func(n int) string { return strconv.Itoa(n << 20) }
	for name, body := range map[string]string{
		"memory.current":  mb(currentMB) + "\n",
		"memory.stat":     "anon 0\ninactive_file " + mb(inactiveFileMB) + "\n",
		"memory.pressure": "some avg10=0.00 avg60=0.00 avg300=0.00 total=0\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// The worker reports each job's working set by id, and the two slices'
// totals without counting a job inside a slice twice.
func TestJobsMemoryReadsJobsAndSlices(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "cgroup.controllers"), []byte("memory\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	containers := filepath.Join(root, "takt.slice", ContainersSlice)
	here := filepath.Join(root, "user.slice", "user-1000.slice", "user@1000.service", "takt.slice", "takt-jobs.slice")
	writeCgroup(t, containers, 5000, 1000)
	writeCgroup(t, here, 700, 200)
	jobA := filepath.Join(containers, "docker-aaa.scope")
	sidecar := filepath.Join(containers, "docker-bbb.scope")
	jobB := filepath.Join(here, "takt-job-b-r0.scope")
	writeCgroup(t, jobA, 3000, 500)
	writeCgroup(t, sidecar, 900, 0)
	writeCgroup(t, jobB, 600, 100)
	was := dockerContainerName
	dockerContainerName = func(id string) (string, bool) {
		return map[string]string{"aaa": "/takt-job-a-r1", "bbb": "/takt-job-a-r1-db"}[id], true
	}
	t.Cleanup(func() { dockerContainerName = was; containerJobs.Delete("aaa"); containerJobs.Delete("bbb") })

	byJob, containersMB, hereMB, ok := jobsMemory(root)
	if !ok {
		t.Fatal("a cgroup v2 tree was not recognised")
	}
	if byJob["job-a"] != 2500 || byJob["job-b"] != 500 || len(byJob) != 2 {
		t.Fatalf("per job %v, want job-a 2500 and job-b 500", byJob)
	}
	if containersMB != 4000 || hereMB != 500 {
		t.Fatalf("slices %d and %d, want 4000 and 500", containersMB, hereMB)
	}
	if _, _, _, ok := jobsMemory(t.TempDir()); ok {
		t.Fatal("no cgroup tree: nothing to measure")
	}
}

// Each slice's ceiling is the budget less what the other uses, never
// below the floor.
func TestBudgetCeilings(t *testing.T) {
	c, h := budgetCeilings(60000, 40000, 5000)
	if c != 55000 || h != 20000 {
		t.Fatalf("ceilings %d and %d, want 55000 and 20000", c, h)
	}
	if c, h := budgetCeilings(500, 400, 400); c != budgetFloorMB || h != budgetFloorMB {
		t.Fatalf("ceilings %d and %d, want the floor", c, h)
	}
}
