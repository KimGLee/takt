package coord

import (
	"fmt"
	"testing"
	"time"

	"takt.now/takt/internal/model"
	"takt.now/takt/internal/sched"
)

// Changing which worker owns the coordinator must not change a shipped
// job's execution boundary. Use real submission and planning with fixed
// probes so these tests need neither hardware nor image downloads.
func TestCoordinatorPlacementMatrix(t *testing.T) {
	for _, owner := range []string{"linux", "mac", "pc"} {
		t.Run(owner, func(t *testing.T) {
			c, err := New(Config{StateDir: t.TempDir()})
			if err != nil {
				t.Fatal(err)
			}
			defer c.Close()
			linux := model.Machine{Name: "linux", OS: "linux", Arch: "amd64", Features: []string{"linux", "amd64", "docker", "mxc", "linux-sandbox", "windows", "windows-vm", "kvm", model.WindowsSetupFeature}, WindowsVMs: new(true), Docker: &model.DockerEngine{Platform: "linux/amd64", CPUs: 12, MemMB: 24576}}
			mac := model.Machine{Name: "mac", OS: "darwin", Arch: "arm64", Features: []string{"darwin", "arm64", "macos", "mxc", "macos-vm", "macos-vm-xcode", "metal"}, MacOSVMs: new(true)}
			win := model.Machine{Name: "pc", OS: "windows", Arch: "amd64", Features: []string{"windows", "amd64", "git", "mxc"}}
			ms := []model.Machine{linux, mac, win}
			for i := range ms {
				m := &ms[i]
				m.Online = true
				m.Coordinator = m.Name == owner
				m.Cores = 12
				m.MemTotalMB = 32768
				m.MemAvailMB = 28000
				if err := c.store.UpsertMachine(*m); err != nil {
					t.Fatal(err)
				}
			}
			for _, tc := range []struct{ name, feature, policy, host, execution string }{
				{"image", "", "", "linux", "container"},
				{"sandbox", "", "sandbox", "linux", "MXC sandbox"},
				{"mac", "darwin", "", "mac", "MXC sandbox"},
				{"metal", "metal", "", "mac", sched.VMMacOS},
				{"mac guest", "darwin", "isolated", "mac", sched.VMMacOS},
				{"xcode", "xcode", "", "mac", sched.VMMacOS},
				{"simulator", "ios-simulator", "", "mac", sched.VMMacOS},
				{"windows", "windows", "", "pc", "MXC sandbox"},
				{"windows guest", "windows", "isolated", "linux", sched.VMWindows},
				{"windows setup", "windows", "", "linux", sched.VMWindows},
				{"explicit guest", "windows-vm", "", "linux", sched.VMWindows},
				{"local", "", "", owner, "local checkout"},
			} {
				t.Run(tc.name, func(t *testing.T) {
					j := model.Job{Command: fmt.Sprintf("echo %s", tc.name), RepoID: "repo", SnapshotRef: "snap", Isolation: tc.policy, Detached: true, Needs: model.Needs{Cores: 2, MemMB: 4096}}
					if tc.feature != "" {
						j.Needs.Features = []string{tc.feature}
					}
					switch tc.name {
					case "image":
						j.Container = &model.Container{Image: "fixture"}
					case "windows setup":
						j.WindowsSetup = "echo setup"
					case "local":
						j.Here = true
						j.RepoID = ""
						j.SnapshotRef = ""
						j.WorkDir = t.TempDir()
					}
					job, err := c.Submit(j)
					if err != nil {
						t.Fatal(err)
					}
					actions := sched.Plan(sched.Snapshot{Now: time.Now(), Machines: ms, Queued: []model.Job{job}})
					if len(actions) != 1 || actions[0].Kind != sched.ActionStart || actions[0].Machine != tc.host {
						t.Fatalf("expected %s on %s, actions %+v needs %v", tc.execution, tc.host, actions, job.Needs.Features)
					}
					for _, m := range ms {
						if m.Name == tc.host {
							job.VM = sched.VMKind(m, job)
							job.Machine = m.Name
						}
					}
					if job.Execution() != tc.execution {
						t.Fatalf("got %s, want %s", job.Execution(), tc.execution)
					}
				})
			}
		})
	}
}
