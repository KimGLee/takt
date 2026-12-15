package panel

import (
	"fmt"
	"time"

	"takt.now/takt/internal/model"
)

// Only expose the fields used by the dashboard. Job commands, credentials,
// environment, log output and pairing codes stay on the selected machine.
type machinePanel struct {
	OS          string             `json:"os"`
	Budget      int                `json:"budget,omitempty"`
	Pressure    []string           `json:"pressure,omitempty"`
	Online      bool               `json:"online"`
	Coordinator bool               `json:"coordinator"`
	Paused      bool               `json:"paused"`
	Interactive bool               `json:"interactive"`
	AutoSleep   bool               `json:"auto_sleep"`
	Submit      bool               `json:"submit"`
	SleepBlock  string             `json:"sleep_block,omitempty"`
	CanWake     bool               `json:"can_wake,omitempty"`
	Readiness   []string           `json:"readiness,omitempty"`
	Metrics     []string           `json:"metrics,omitempty"`
	Runs        []model.Capability `json:"runs,omitempty"`
	KeepCores   int                `json:"keep_cores"`
	KeepMem     int                `json:"keep_mem"`
	SleepAfter  int                `json:"sleep_after"`
}

func machinePanelFor(m model.MachineStatus) *machinePanel {
	off := !m.Online && !m.ShutDownAt.IsZero() && m.Power != nil && m.Power.Wakeable && m.Power.MAC != ""
	p := &machinePanel{
		Online: m.Online, Coordinator: m.Coordinator, Paused: m.Paused(),
		Interactive: m.InteractiveOn, AutoSleep: m.AutoSleep, Submit: !m.SubmitOff,
		SleepBlock: clean(m.SleepWhyNot), CanWake: !m.Coordinator && !m.Online &&
			(m.MachineState() == model.StateAsleep || off) && !m.LidClosed && m.WakeFailures < 3,
		KeepCores: m.KeepCores, KeepMem: m.KeepMemMB, SleepAfter: m.SleepAfterSec, Runs: m.Runs,
	}
	p.OS = map[string]string{"darwin": "macOS", "linux": "Linux", "windows": "Windows"}[m.OS]
	p.Budget = m.JobsBudgetMB
	for _, a := range m.SessionsAtCap {
		p.Pressure = append(p.Pressure, join(a.Agent, a.Project, fmt.Sprintf("waiting for memory %.0f%% · %d/%d MB", a.PSIFull, a.MemMB, a.CapMB)))
	}
	if !m.Online {
		return p
	}
	for _, item := range m.Readiness {
		p.Readiness = append(p.Readiness, join(item.What, item.Detail, item.Fix))
	}
	p.Metrics = append(p.Metrics, fmt.Sprintf("CPU · %d cores · %.1f%% used", m.Cores, m.CPUUsePct))
	if m.MemTotalMB > 0 {
		p.Metrics = append(p.Metrics, fmt.Sprintf("Memory · %.1fG free of %.1fG", float64(m.MemAvailMB)/1024, float64(m.MemTotalMB)/1024))
	}
	for _, g := range m.GPUs {
		p.Metrics = append(p.Metrics, join("GPU", g.Model, g.Driver))
	}
	if m.FreeDiskGB > 0 {
		p.Metrics = append(p.Metrics, fmt.Sprintf("Disk · %dG free", m.FreeDiskGB))
	}
	if t := m.Telemetry; t != nil {
		p.Metrics = append(p.Metrics, fmt.Sprintf("CPU · %.1f%% user · %.1f%% system", t.CPUUserPct, t.CPUSysPct))
		if t.DiskIOKnown {
			p.Metrics = append(p.Metrics, join("Disk", "read "+rate(t.DiskReadBPS), "write "+rate(t.DiskWriteBPS)))
		}
		if t.NetKnown {
			p.Metrics = append(p.Metrics, join("Network", "↓ "+rate(t.NetRxBPS), "↑ "+rate(t.NetTxBPS)))
		}
	}
	return p
}

func (s *snapshot) dashboard(st model.StatusSummary, now time.Time) {
	s.Taught = st.AgentsTaught
	s.Draining = st.Draining
	s.PendingPairs = len(st.Pairs)
	s.GitFix = clean(st.CoordinatorGitFix)
	for _, j := range st.Recent {
		r := jobRow(j, nil, now)
		r.Kind = "recent"
		at := j.EndedAt
		if at.IsZero() {
			at = j.StartedAt
		}
		if at.IsZero() {
			at = j.CreatedAt
		}
		r.At = at.UnixMilli()
		r.Detail = join(j.Project, j.Machine, j.RequestedBy)
		r.Hint = string(j.State)
		if !j.StartedAt.IsZero() && j.EndedAt.After(j.StartedAt) {
			r.Hint = join(r.Hint, fleetDuration(j.EndedAt.Sub(j.StartedAt)))
		}
		s.Log = append(s.Log, r)
	}
	for _, e := range st.Events {
		s.Log = append(s.Log, row{Retryable: e.Retryable, Kind: "event", ID: fmt.Sprint(e.ID), Title: join(e.Machine, e.Kind), Detail: clean(e.Text), Badge: "failed", At: e.At.UnixMilli()})
	}
}

// Match fmtDur in the dashboard, including seconds for short jobs.
func fleetDuration(d time.Duration) string {
	if d < time.Minute {
		return fmt.Sprintf("%.0fs", max(0, d.Seconds()))
	}
	if d < time.Hour {
		return fmt.Sprintf("%dm%02ds", d/time.Minute, d/time.Second%60)
	}
	return fmt.Sprintf("%dh%02dm", d/time.Hour, d/time.Minute%60)
}
