//go:build !windows

package worker

import (
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"testing"
	"time"
)

func TestParseGPUApps(t *testing.T) {
	got := parseGPUApps("4908, 517\n3328614, 7718\n4151186, 2576\n77, [N/A]\n\nnot a row\n")
	want := []gpuApp{{4908, 517}, {3328614, 7718}, {4151186, 2576}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("parsed %v, want %v", got, want)
	}
	if got := parseGPUApps(""); len(got) != 0 {
		t.Fatalf("no processes: parsed %v", got)
	}
}

// fakeProc writes /proc/<pid>/cgroup under root.
func fakeProc(t *testing.T, root string, pid int, cgroup string) {
	t.Helper()
	dir := filepath.Join(root, strconv.Itoa(pid))
	must(t, os.MkdirAll(dir, 0o755))
	must(t, os.WriteFile(filepath.Join(dir, "cgroup"), []byte("0::"+cgroup+"\n"), 0o644))
}

// Each process's GPU memory goes to the job it runs in: a container job by
// its container's name, a job in place by its scope. What is no job's (a
// model server, a job's sidecar) is left out.
func TestGPUMemoryByJob(t *testing.T) {
	root := t.TempDir()
	cid := "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	fakeProc(t, root, 10, "/takt.slice/takt-containers.slice/docker-aaa.scope")
	fakeProc(t, root, 11, "/takt.slice/takt-containers.slice/docker-aaa.scope/nested")
	fakeProc(t, root, 12, "/takt.slice/takt-containers.slice/docker-bbb.scope")
	fakeProc(t, root, 13, "/user.slice/user-1000.slice/user@1000.service/takt.slice/takt-jobs.slice/takt-job-b-r0.scope")
	fakeProc(t, root, 14, "/user.slice/user-1000.slice/user@1000.service/app.slice/ollama.service")
	fakeProc(t, root, 15, "/docker/"+cid)
	was := dockerContainerName
	dockerContainerName = func(id string) (string, bool) {
		name, ok := map[string]string{"aaa": "/takt-job-a-r1", "bbb": "/takt-job-a-r1-db", cid: "/takt-job-c-r2"}[id]
		return name, ok
	}
	t.Cleanup(func() {
		dockerContainerName = was
		for _, id := range []string{"aaa", "bbb", cid} {
			containerJobs.Delete(id)
		}
	})
	apps := []gpuApp{{10, 2000}, {11, 500}, {12, 300}, {13, 3275}, {14, 7718}, {15, 100}, {999, 50}}
	got := gpuMemByJob(apps, root)
	want := map[string]int{"job-a": 2500, "job-b": 3275, "job-c": 100}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("by job %v, want %v", got, want)
	}
}

// The worker reads at most every gpuAppsEvery, keeps each job's peak for
// its result, and forgets it when a new attempt starts.
func TestGPUMemoryReadingsAndPeaks(t *testing.T) {
	root := t.TempDir()
	fakeProc(t, root, 20, "/user.slice/user-1000.slice/user@1000.service/takt.slice/takt-jobs.slice/takt-peaky-r0.scope")
	was := nvidiaGPUApps
	calls, mem, ok := 0, 3000, true
	nvidiaGPUApps = func() ([]gpuApp, bool) {
		calls++
		return []gpuApp{{20, mem}}, ok
	}
	reset := func() {
		gpuMemLast.Lock()
		gpuMemLast.at, gpuMemLast.byJob, gpuMemLast.ok, gpuMemLast.peaks = time.Time{}, nil, false, nil
		gpuMemLast.Unlock()
	}
	reset()
	t.Cleanup(func() { nvidiaGPUApps = was; reset() })

	now := time.Now()
	if by, measured := jobsGPUMemAt(now, root); !measured || by["peaky"] != 3000 {
		t.Fatalf("first reading %v (measured %v)", by, measured)
	}
	mem = 5000
	if by, _ := jobsGPUMemAt(now.Add(time.Second), root); by["peaky"] != 3000 || calls != 1 {
		t.Fatalf("a second later: %v after %d calls, want the reading kept", by, calls)
	}
	jobsGPUMemAt(now.Add(gpuAppsEvery), root)
	mem = 1000
	if by, _ := jobsGPUMemAt(now.Add(2*gpuAppsEvery), root); by["peaky"] != 1000 || calls != 3 {
		t.Fatalf("later: %v after %d calls", by, calls)
	}
	if p := gpuPeakMB("peaky"); p != 5000 {
		t.Fatalf("peak %d, want 5000", p)
	}
	forgetGPUPeak("peaky")
	if p := gpuPeakMB("peaky"); p != 0 {
		t.Fatalf("peak %d after a new attempt started, want none", p)
	}
	// nvidia-smi gone or not answering: not measured.
	ok = false
	if _, measured := jobsGPUMemAt(now.Add(3*gpuAppsEvery), root); measured {
		t.Fatal("measured without nvidia-smi")
	}
}
