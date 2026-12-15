package coord

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"takt.now/takt/internal/model"
	"takt.now/takt/internal/sched"
)

func TestJobsAskForNeedsNotMachines(t *testing.T) {
	j := model.Job{Needs: model.Needs{Features: []string{"on:gpubox"}}}
	if err := placeByNeeds(&j, "workstation"); !errors.Is(err, ErrPinnedToMachine) {
		t.Fatalf("a machine pin got through: %v", err)
	}

	// --here over the socket runs on the coordinator's own machine.
	here := model.Job{Here: true}
	if err := placeByNeeds(&here, "workstation"); err != nil || !slices.Equal(here.Needs.Features, []string{"on:workstation"}) {
		t.Fatalf("not a here-job: %v %+v", err, here)
	}
	// ...which has to run a worker to take it.
	if err := placeByNeeds(&model.Job{Here: true}, ""); !errors.Is(err, ErrNoWorkerHere) {
		t.Fatalf("a here-job with no worker here: %v", err)
	}

	// Takt's own canary pins on purpose; the old plain gpu becomes cuda.
	op := model.Job{PinMachine: "gpubox", Needs: model.Needs{Features: []string{"gpu"}}}
	if err := placeByNeeds(&op, "workstation"); err != nil || !slices.Equal(op.Needs.Features, []string{"cuda", "on:gpubox"}) {
		t.Fatalf("operator pin: %v %v", err, op.Needs.Features)
	}
	if got := describeNeeds([]string{"on:workstation"}, true); got != "runs here on workstation" {
		t.Fatalf("%q", got)
	}
}

func TestHereJobsRunOnlyOnTheSubmittingMachine(t *testing.T) {
	now := time.Now()
	local := model.Machine{Name: "workstation", Coordinator: true, OS: "linux", Cores: 24, MemTotalMB: 60000, MemAvailMB: 40000, Online: true, Features: []string{"linux"}}
	gpubox := model.Machine{Name: "gpubox", OS: "linux", Cores: 12, MemTotalMB: 31000, MemAvailMB: 25000, Online: true, Features: []string{"linux", "gpu"}}
	j := model.Job{Here: true, WorkDir: "/home/dev/Work/app", Needs: model.Needs{Cores: 2, MemMB: 2048}}
	if err := placeByNeeds(&j, local.Name); err != nil {
		t.Fatal(err)
	}
	if sched.MachineFitsStatic(gpubox, j, j.Needs, now) {
		t.Fatal("a here-job was moved to another machine")
	}
	if !sched.MachineFitsStatic(local, j, j.Needs, now) {
		t.Fatal("a here-job didn't fit the machine it was submitted on")
	}
}

func TestHereJobsFromAnotherMachineRunOnItsWorker(t *testing.T) {
	now := time.Now()
	local := model.Machine{Name: "workstation", Coordinator: true, OS: "linux", Cores: 24, MemTotalMB: 60000, MemAvailMB: 40000, Online: true, Features: []string{"linux"}}
	gpubox := model.Machine{Name: "gpubox", OS: "linux", Cores: 12, MemTotalMB: 31000, MemAvailMB: 25000, Online: true, Features: []string{"linux", "gpu"}}
	mac := model.Machine{Name: "build-mac", OS: "darwin", Cores: 10, MemTotalMB: 16000, MemAvailMB: 12000, Online: true, Features: []string{"darwin", "macos-vm"}}
	for _, m := range []model.Machine{gpubox, mac} {
		j := model.Job{Here: true, Submitter: m.Name, WorkDir: "/work/app", Needs: model.Needs{Cores: 2, MemMB: 2048}}
		if err := placeByNeeds(&j, local.Name); err != nil {
			t.Fatal(err)
		}
		if !sched.MachineFitsStatic(m, j, j.Needs, now) {
			t.Fatalf("a here-job from %s didn't fit it: %s", m.Name, explainRefusal(m, sched.Usage{}, j, j.Needs, now))
		}
		if sched.MachineFitsStatic(local, j, j.Needs, now) {
			t.Fatalf("a here-job from %s moved to the coordinator's machine", m.Name)
		}
	}
}

func TestAnUnshippedCheckoutRequiresHere(t *testing.T) {
	c, err := New(Config{StateDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	_ = c.AddMachine(model.Machine{Name: "workstation", Coordinator: true})
	j, err := c.Submit(model.Job{Command: "true", WorkDir: "/work/app", Detached: true})
	if err == nil || j.Here {
		t.Fatalf("implicit local checkout: %+v %v", j, err)
	}
}

func TestAutomaticPlatformNeverSelectsBareHost(t *testing.T) {
	for _, tc := range []struct{ os, feature, native, vm string }{{"darwin", "xcode", "macos-native", "macos-vm"}, {"windows", "windows", "windows-native", "windows-vm"}} {
		for _, sandbox := range []bool{false, true} {
			for _, setup := range []bool{false, true} {
				m := model.Machine{OS: tc.os, Online: true, Features: []string{tc.os, tc.native, tc.feature, "git"}}
				if sandbox {
					m.Features = append(m.Features, "mxc")
				}
				j := model.Job{Needs: model.Needs{Features: []string{tc.feature}}}
				err := resolvePlatform(&j, []model.Machine{m}, setup)
				if !sandbox && !(setup && tc.os == "windows") {
					if err == nil {
						t.Fatal("automatic job on a bare host should explain missing isolation")
					}
					continue
				}
				if err != nil {
					t.Fatal(err)
				}
				want := tc.vm
				if sandbox && !(setup && tc.os == "windows") {
					want = "mxc"
				}
				if !slices.Contains(j.Needs.Features, want) {
					t.Fatalf("%v setup=%v want %s got %+v", m, setup, want, j)
				}
			}
		}
	}
}

func TestMacUsesCheapestReadyBoundary(t *testing.T) {
	on := true
	m := model.Machine{Name: "mini", OS: "darwin", Online: true, MacOSVMs: &on, Features: []string{"darwin", "mxc", "macos", "macos-vm", "macos-vm-xcode"}}
	maskCapabilities(&m)
	for _, tc := range []struct{ feature, isolation, vm string }{
		{"darwin", "sandbox", ""}, {"xcode", "isolated", sched.VMMacOS},
	} {
		j := model.Job{SnapshotRef: "snap", Needs: model.Needs{Features: []string{tc.feature}}}
		if err := resolvePlatform(&j, []model.Machine{m}, false); err != nil || j.Isolation != tc.isolation || sched.VMKind(m, j) != tc.vm || !sched.RunsKind(m, j, j.Needs) {
			t.Fatalf("%s: %+v %v", tc.feature, j, err)
		}
	}
	j := model.Job{Needs: model.Needs{Features: []string{"macos-native"}}}
	if sched.RunsKind(m, j, j.Needs) {
		t.Fatal("VM mode exposed bare host")
	}
	m.Features = []string{"darwin", "macos-vm"}
	j.Needs.Features = []string{"xcode"}
	if err := resolvePlatform(&j, []model.Machine{m}, false); err == nil || !strings.Contains(err.Error(), "71 GB") {
		t.Fatalf("missing Xcode guest: %v", err)
	}
}
