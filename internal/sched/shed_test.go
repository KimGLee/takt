package sched

import (
	"testing"
	"time"

	"takt.now/takt/internal/model"
)

func linuxMachine(availMB int, psi float64) model.Machine {
	return model.Machine{Name: "chalk", OS: "linux", Online: true, Cores: 24, MemTotalMB: 63488, MemAvailMB: availMB, MemPSI: psi}
}

func TestShortOfMemory(t *testing.T) {
	cases := []struct {
		name string
		m    model.Machine
		want string // "" when it has enough
	}{
		{"plenty free and calm", linuxMachine(20000, 2), ""},
		{"busy but under the shed pressure", linuxMachine(20000, 15), ""},
		{"less free than the system's headroom", linuxMachine(1500, 0), "1.5 GB memory free, less than the 2 GB kept for the system"},
		{"sessions waiting on memory", linuxMachine(6000, 40), "memory pressure 40% outside its jobs"},
		{"no reading yet", linuxMachine(0, 0), ""},
	}
	for _, tc := range cases {
		if got := ShortOfMemory(tc.m); got != tc.want {
			t.Errorf("%s: %q, want %q", tc.name, got, tc.want)
		}
	}
	mac := linuxMachine(100, 90)
	mac.OS = "darwin"
	if got := ShortOfMemory(mac); got != "" {
		t.Errorf("a Mac reports no PSI or MemAvailable to judge by: %q", got)
	}
	gone := linuxMachine(100, 90)
	gone.Online = false
	if got := ShortOfMemory(gone); got != "" {
		t.Errorf("an offline machine's last figures are stale: %q", got)
	}
}

func TestShedVictimIsTheNewestOfTheLowestClass(t *testing.T) {
	t0 := time.Date(2026, 12, 14, 1, 0, 0, 0, time.UTC)
	running := []model.Job{
		{ID: "release", Machine: "chalk", Priority: model.PriorityShip, StartedAt: t0.Add(3 * time.Hour)},
		{ID: "old-render", Machine: "chalk", Priority: model.PriorityExplore, StartedAt: t0},
		{ID: "new-render", Machine: "chalk", Priority: model.PriorityExplore, StartedAt: t0.Add(time.Hour)},
		{ID: "check", Machine: "chalk", Priority: model.PriorityCheck, StartedAt: t0.Add(2 * time.Hour)},
		{ID: "elsewhere", Machine: "flow", Priority: model.PriorityIdle, StartedAt: t0},
		{ID: "attached", Machine: "chalk", Priority: model.PriorityIdle, AttachedTo: "check", StartedAt: t0},
	}
	j, ok := ShedVictim("chalk", running, nil)
	if !ok || j.ID != "new-render" {
		t.Fatalf("victim %q (%v), want new-render", j.ID, ok)
	}
	j, ok = ShedVictim("chalk", running, map[string]string{"new-render": "going back"})
	if !ok || j.ID != "old-render" {
		t.Fatalf("with new-render already going back: %q (%v), want old-render", j.ID, ok)
	}
	if _, ok := ShedVictim("mac-mini", running, nil); ok {
		t.Fatal("nothing runs on mac-mini")
	}
}
