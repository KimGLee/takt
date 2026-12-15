package panel

import (
	"fmt"
	"time"

	"takt.now/takt/internal/model"
)

// Demo never reads sign-ins, sessions or a coordinator and offers no actions.
func sampleData(view string, now time.Time) []byte {
	t := func(d time.Duration) string { return now.Add(d).Format(time.RFC3339) }
	if view == "agents" {
		return []byte(fmt.Sprintf(`{"sessions":[
          {"agent":"Claude Code","account":"Work","pid":2109,"scratch":"…/scratch/7d4be319","cwd":"~/journal","since":"%s","active":true,"protected":true,"memory_bytes":688128000},
          {"agent":"Codex","account":"Studio","pid":4128,"scratch":"…/scratch/0be3271f","cwd":"~/engine","since":"%s","active":true,"protected":true,"memory_bytes":324009984},
          {"agent":"Pi","scratch":"…/scratch/98a7be23","cwd":"~/design"}
        ]}`, t(-124*time.Minute), t(-43*time.Minute)))
	}
	return []byte(fmt.Sprintf(`{"providers":[
      {"id":"claude","name":"Claude Code","active":"work","accounts":[
        {"id":"work","name":"Work","plan":"Max 20x","windows":[{"name":"Session","used":68,"reset":"%s"},{"name":"Fable Weekly","used":72},{"name":"Weekly","used":42,"reset":"%s"}]},
        {"id":"home","name":"Personal","plan":"Pro","windows":[{"name":"Session","used":14,"reset":"%s"},{"name":"Weekly","used":23,"reset":"%s"}]}]},
      {"id":"codex","name":"Codex","active":"studio","accounts":[
        {"id":"studio","name":"Studio","plan":"Business","windows":[{"name":"Session","used":92,"reset":"%s"},{"name":"Weekly","used":52,"reset":"%s"}]}]},
      {"id":"agy","name":"Antigravity","active":"home","accounts":[
        {"id":"home","name":"Personal","plan":"Pro","windows":[{"name":"Gemini","used":32,"reset":"%s"},{"name":"Claude","used":17,"reset":"%s"}]}]}
    ]}`, t(134*time.Minute), t(75*time.Hour), t(222*time.Minute), t(132*time.Hour), t(23*time.Minute), t(40*time.Hour), t(186*time.Minute), t(76*time.Minute)))
}

func sampleFleet(now time.Time) snapshot {
	return fleet(model.StatusSummary{
		MedianSubmitSec: 5, P90SubmitSec: 32, Machines: []model.MachineStatus{
			{Machine: model.Machine{Name: "atlas", GPUs: []model.GPU{{UtilKnown: true, UtilPct: 16}}, FreeDiskGB: 608, Telemetry: &model.MachineTelemetry{NetKnown: true, NetRxBPS: 12000}, Load1: 5.1, Online: true, OS: "linux", Arch: "amd64", Cores: 24, CPUUsePct: 72, MemTotalMB: 65536, MemAvailMB: 24064}, RunningJobs: 1},
			{Machine: model.Machine{Name: "mini", AutoSleep: true, Load1: 2.4, Online: true, OS: "darwin", Arch: "arm64", Cores: 10, CPUUsePct: 41, MemTotalMB: 16384, MemAvailMB: 9152}, RunningJobs: 1},
			{Machine: model.Machine{Name: "notebook", OS: "windows", Arch: "amd64", State: "asleep"}},
		},
		Running: []model.Job{
			{Kind: "Unit tests", Priority: model.PriorityShip, Needs: model.Needs{Cores: 8, MemMB: 12288}, Project: "journal", Machine: "atlas", State: model.StateRunning, StartedAt: now.Add(-4 * time.Minute)},
			{Kind: "Xcode build", Priority: model.PriorityCheck, Needs: model.Needs{Cores: 6, MemMB: 4096}, Project: "studio", Machine: "mini", State: model.StateRunning, StartedAt: now.Add(-2 * time.Minute)},
		},
		Queued: []model.Job{{Kind: "Integration tests", Priority: model.PriorityExplore, CreatedAt: now.Add(-3 * time.Minute), Needs: model.Needs{Cores: 8, MemMB: 16384}, Project: "engine", State: model.StateQueued, WaitReason: "Waiting for a free GPU"}},
	}, now)
}
