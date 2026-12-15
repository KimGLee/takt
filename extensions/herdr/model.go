// Package panel shares a presentation model between the terminal and Herdr
// desktop. Only fields actually drawn by the panel cross the Core connection.
package panel

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
	"unicode"

	"takt.now/takt/internal/accounts"
	"takt.now/takt/internal/coord"
	"takt.now/takt/internal/model"
)

type snapshot struct {
	View    string `json:"view"`
	Summary string `json:"summary"`
	Rows    []row  `json:"rows"`
	Empty   string `json:"empty,omitempty"`
	Demo    bool   `json:"demo,omitempty"`
}

type row struct {
	Title     string  `json:"title"`
	Subtitle  string  `json:"subtitle,omitempty"`
	Detail    string  `json:"detail,omitempty"`
	Hint      string  `json:"hint,omitempty"`
	Badge     string  `json:"badge,omitempty"`
	Highlight bool    `json:"highlight,omitempty"`
	Warning   string  `json:"warning,omitempty"`
	Meters    []meter `json:"meters,omitempty"`
	Provider  string  `json:"provider,omitempty"`
	Account   string  `json:"account,omitempty"`
	Switch    bool    `json:"switch,omitempty"`
	Auto      *bool   `json:"auto,omitempty"`
	Impact    string  `json:"impact,omitempty"`
}
type meter struct {
	Name    string  `json:"name"`
	Used    float64 `json:"used"`
	Hint    string  `json:"hint,omitempty"`
	Tooltip string  `json:"tooltip,omitempty"`
}

// Only the session facts needed here are projected from takt sessions --json.
type sessions struct {
	Sessions []struct {
		Agent, Account, Cwd, Scratch, Since string
		PID                                 int
		Active, Protected                   bool
		Memory                              uint64 `json:"memory_bytes"`
	}
}

func command(ctx context.Context, args ...string) ([]byte, error) {
	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	return exec.CommandContext(ctx, exe, args...).Output()
}

func load(ctx context.Context, stateDir, view string, demo bool) (snapshot, error) {
	now := time.Now()
	if view == "fleet" {
		if demo {
			return sampleFleet(now), nil
		}
		st, err := coord.NewClient(stateDir).Status(ctx)
		if err != nil {
			return snapshot{}, fmt.Errorf("coordinator unavailable, check takt status")
		}
		return fleet(st, now), nil
	}
	if view == "accounts" {
		var a accounts.Snapshot
		var err error
		if demo {
			err = json.Unmarshal(sampleData(view, now), &a)
		} else {
			a, err = accounts.List(ctx, false)
		}
		if err != nil {
			return snapshot{}, fmt.Errorf("could not load accounts, check takt accounts")
		}
		return accountRows(a, now, demo), nil
	}
	var data []byte
	var err error
	if demo {
		data = sampleData(view, now)
	} else {
		data, err = command(ctx, "sessions", "--json")
	}
	var s sessions
	if err != nil || json.Unmarshal(data, &s) != nil {
		return snapshot{}, fmt.Errorf("could not load sessions, check takt sessions")
	}
	return agentRows(s, now), nil
}

func accountRows(data accounts.Snapshot, now time.Time, demo bool) snapshot {
	s := snapshot{View: "accounts", Demo: demo, Rows: []row{}}
	providers := 0
	for _, p := range data.Providers {
		if len(p.Accounts) == 0 {
			continue
		}
		providers++
		for i, a := range p.Accounts {
			active := a.ID == p.Active
			r := row{Title: clean(p.Name), Provider: p.ID, Account: a.ID, Subtitle: join(a.Name, a.Plan), Warning: clean(a.Warning), Impact: clean(p.Impact)}
			if active && (p.Switchable || len(a.Windows) > 0) {
				r.Badge = "Selected"
				r.Highlight = true
			}
			if p.Switchable && len(p.Accounts) > 1 && !demo {
				r.Switch = !active
				if i == 0 && p.AutoSupported {
					r.Auto = &p.Auto
				}
			}
			if a.Stale && len(a.Windows) > 0 && r.Warning == "" {
				r.Warning = "Last known limits"
			}
			for _, w := range a.Windows {
				m := meter{Name: clean(w.Name), Used: math.Max(0, math.Min(w.Used, 100))}
				if reset, err := time.Parse(time.RFC3339, w.Reset); err == nil {
					m.Hint = "Due"
					if reset.After(now) {
						m.Hint = duration(reset.Sub(now))
					}
					m.Tooltip = "Resets " + reset.Local().Format("Mon 2 Jan 15:04 MST")
				}
				r.Meters = append(r.Meters, m)
			}
			if len(r.Meters) == 0 {
				r.Detail = "Usage unavailable"
				r.Hint = r.Warning
				r.Warning = ""
			}
			if t, err := time.Parse(time.RFC3339, a.Updated); err == nil {
				for j := range r.Meters {
					m := &r.Meters[j]
					m.Tooltip = join(m.Tooltip, "Updated "+duration(now.Sub(t))+" ago")
				}
			}
			s.Rows = append(s.Rows, r)
		}
	}
	s.Summary = join(count(len(s.Rows), "account"), count(providers, "provider"))
	if len(s.Rows) == 0 {
		s.Empty = "No accounts yet. Run takt accounts --help on this host to add one."
	}
	return s
}

func agentRows(data sessions, now time.Time) snapshot {
	s := snapshot{View: "agents", Rows: []row{}}
	active, protected := 0, 0
	// Keep retained scratch below live work even if a previous agent started first.
	for _, live := range []bool{true, false} {
		for _, a := range data.Sessions {
			if live != a.Active {
				continue
			}
			r := row{Title: join(a.Agent, a.Account), Badge: "Retained", Detail: clean(a.Scratch)}
			if a.Cwd != "" {
				r.Subtitle = clean(filepath.Base(a.Cwd))
			}
			if live {
				active++
				r.Badge = "Unprotected"
				if a.Protected {
					protected++
					r.Highlight = true
					r.Badge = "Protected"
				}
				if a.PID > 0 {
					r.Subtitle = join(r.Subtitle, fmt.Sprintf("PID %d", a.PID))
				}
				if a.Memory > 0 {
					r.Subtitle = join(r.Subtitle, fmt.Sprintf("%.0f MiB", float64(a.Memory)/(1<<20)))
				}
				if start, err := time.Parse(time.RFC3339, a.Since); err == nil {
					r.Subtitle = join(r.Subtitle, duration(now.Sub(start)))
				}
			}
			s.Rows = append(s.Rows, r)
		}
	}
	s.Summary = fmt.Sprintf("%d active · %d protected · %d retained", active, protected, len(s.Rows)-active)
	if len(s.Rows) == 0 {
		s.Empty = "No sessions on this host. Start one with takt agent -- codex."
	}
	return s
}

func fleet(st model.StatusSummary, now time.Time) snapshot {
	s := snapshot{View: "fleet", Summary: fmt.Sprintf("%s · %d running · %d queued", count(len(st.Machines), "host"), len(st.Running), len(st.Queued)), Rows: []row{}}
	if st.Draining {
		s.Summary = "Draining · " + s.Summary
	}
	for _, m := range st.Machines {
		state := m.State
		if state == "" {
			state = m.MachineState()
		}
		r := row{Title: clean(m.Name), Subtitle: join(m.OS, m.Arch, count(m.RunningJobs, "job")), Badge: clean(state), Highlight: state == model.StateReady}
		if m.Online {
			r.Meters = []meter{{Name: "CPU", Used: math.Max(0, math.Min(m.CPUUsePct, 100)), Hint: count(m.Cores, "core")}}
			if m.MemTotalMB > 0 {
				used := max(0, m.MemTotalMB-m.MemAvailMB)
				r.Meters = append(r.Meters, meter{Name: "RAM", Used: math.Min(100, 100*float64(used)/float64(m.MemTotalMB)), Hint: fmt.Sprintf("%.1f GiB", float64(used)/1024)})
			}
		}
		s.Rows = append(s.Rows, r)
	}
	for _, jobs := range [][]model.Job{st.Running, st.Queued} {
		for _, j := range jobs {
			name := j.Kind
			if name == "" {
				name = j.ID
			}
			r := row{Title: clean(name), Subtitle: join(j.Project, j.Machine, j.VM), Badge: clean(string(j.State)), Highlight: j.State == model.StateRunning}
			if j.State == model.StateQueued {
				r.Detail = clean(j.WaitReason)
			}
			if j.State == model.StateRunning && !j.StartedAt.IsZero() {
				r.Subtitle = join(r.Subtitle, duration(now.Sub(j.StartedAt)))
			}
			s.Rows = append(s.Rows, r)
		}
	}
	if len(s.Rows) == 0 {
		s.Empty = "No workers connected. Run takt doctor to check this host."
	}
	return s
}

// Never let machine names, cwd or a provider response write terminal controls.
func clean(v string) string {
	return strings.TrimSpace(strings.Map(func(r rune) rune {
		if !unicode.IsPrint(r) {
			return ' '
		}
		return r
	}, v))
}
func join(fields ...string) string {
	var nonempty []string
	for _, v := range fields {
		if v = clean(v); v != "" {
			nonempty = append(nonempty, v)
		}
	}
	return strings.Join(nonempty, " · ")
}
func count(n int, noun string) string {
	if n != 1 {
		noun += "s"
	}
	return fmt.Sprintf("%d %s", n, noun)
}
func duration(d time.Duration) string {
	switch {
	case d < time.Minute:
		return "<1m"
	case d < time.Hour:
		return fmt.Sprintf("%dm", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh %02dm", int(d.Hours()), int(d.Minutes())%60)
	default:
		return fmt.Sprintf("%dd %dh", int(d.Hours())/24, int(d.Hours())%24)
	}
}
