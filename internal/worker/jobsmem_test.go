//go:build linux

package worker

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"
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

// A job's own limit is only a runaway guard where the kernel holds its
// slice to the jobs' budget; without that ceiling it stays the job's size.
func TestMemLimitIsLooseOnlyUnderTheBudgetCeiling(t *testing.T) {
	root := t.TempDir()
	slice := filepath.Join(root, ContainersSlice)
	if err := os.MkdirAll(slice, 0o755); err != nil {
		t.Fatal(err)
	}
	write := func(dir, name, v string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(v), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(root, "cgroup.controllers", "cpu memory\n")
	write(slice, "memory.pressure", "some avg10=0.00 avg60=0.00 avg300=0.00 total=0\n")
	write(slice, "memory.high", "max\n")
	if got := memLimitUnder(root, 2048, true); got != 2048 {
		t.Fatalf("no ceiling: limit %d, want the job's size", got)
	}
	write(slice, "memory.high", "68719476736\n")
	if got := memLimitUnder(root, 2048, true); got != 2048*RunawayMemFactor {
		t.Fatalf("under the ceiling: limit %d, want %d", got, 2048*RunawayMemFactor)
	}
	if got := memLimitUnder(root, 2048, false); got != 2048 {
		t.Fatalf("a job in place has no ceiling here: limit %d", got)
	}
}

func TestJobWorkers(t *testing.T) {
	for _, c := range []struct{ cores, total, want int }{
		{1, 24, 6}, {2, 24, 6}, {8, 24, 8}, {1, 12, 3}, {1, 4, 2}, {1, 1, 1}, {0, 24, 0}, {30, 24, 24}, {2, 0, 2},
	} {
		if got := jobWorkers(c.cores, c.total); got != c.want {
			t.Errorf("jobWorkers(%d, %d) = %d, want %d", c.cores, c.total, got, c.want)
		}
	}
	if pct, ok := parseCPUPressure("some avg10=12.50 avg60=3.00 avg300=1.00 total=1\nfull avg10=0.00\n"); !ok || pct != 12.5 {
		t.Fatalf("cpu pressure %v %v", pct, ok)
	}
}

func TestJobsCPUFromTheCountersBetweenTwoReadings(t *testing.T) {
	root := t.TempDir()
	scope := filepath.Join(root, "user.slice", "user-1000.slice", "user@1000.service", "takt.slice", "takt-jobs.slice", "takt-j1-r0.scope")
	if err := os.MkdirAll(scope, 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(root, "cgroup.controllers"), []byte("cpu memory\n"), 0o644)
	stat := func(usec int64) {
		_ = os.WriteFile(filepath.Join(scope, "cpu.stat"), []byte("usage_usec "+itoa64(usec)+"\nuser_usec 1\n"), 0o644)
	}
	jobsCPULast.at, jobsCPULast.usec, jobsCPULast.cores = time.Time{}, nil, nil
	t0 := time.Now()
	stat(10_000_000)
	if got := jobsCPU(root, t0); got != nil {
		t.Fatalf("one reading gave %v", got)
	}
	stat(32_000_000) // 22 CPU-seconds in 4 seconds
	if got := jobsCPU(root, t0.Add(4*time.Second)); got["j1"] != 5.5 {
		t.Fatalf("cores %v, want 5.5", got)
	}
	stat(99_000_000)
	if got := jobsCPU(root, t0.Add(5*time.Second)); got["j1"] != 5.5 {
		t.Fatalf("a reading a second later changed it: %v", got)
	}
}
