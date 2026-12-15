package main

import (
	"fmt"
	"os"
	"strconv"
	"time"

	"takt.now/takt/internal/protect"
	"takt.now/takt/internal/scratch"
)

type agentSession struct {
	ID          string    `json:"id"`
	Agent       string    `json:"agent"`
	Account     string    `json:"account,omitempty"`
	PID         int       `json:"pid"`
	Cwd         string    `json:"cwd"`
	Scratch     string    `json:"scratch"`
	Since       time.Time `json:"since"`
	Active      bool      `json:"active"`
	Protected   bool      `json:"protected"`
	MemoryBytes uint64    `json:"memory_bytes,omitempty"`
}

func sessions(root string) ([]agentSession, error) {
	entries, err := scratch.List(root)
	if err != nil {
		return nil, err
	}
	rows := make([]agentSession, 0, len(entries))
	for _, e := range entries {
		s := agentSession{ID: e.ID, Agent: e.Agent, Account: e.Account, Cwd: e.Cwd, PID: e.PID, Scratch: e.Dir, Since: e.Since, Active: e.Active}
		if e.Active {
			s.Protected = protect.SessionProtected(e.PID)
			if s.Protected {
				s.MemoryBytes = protect.SessionMemory(e.PID)
			}
		}
		rows = append(rows, s)
	}
	return rows, nil
}

func runSessions(args []string) {
	fs := newFlags("sessions")
	jsonOutput := defineJSONFlag(fs)
	parseFlags("sessions", fs, args)
	noArgs("sessions", fs.Args())
	rows, err := sessions(scratch.Root(os.Getenv))
	if err != nil {
		fatal(err)
	}
	if *jsonOutput {
		printJSON(map[string]any{"sessions": rows})
		return
	}
	if len(rows) == 0 {
		fmt.Println("No agent sessions on this host.")
		return
	}
	for _, s := range rows {
		state := "retained"
		if s.Active {
			state = "active"
			if s.Protected {
				state = "protected"
			}
		}
		fmt.Printf("%-10s %-13s %7d %q\n", state, strconv.Quote(s.Agent), s.PID, s.Scratch)
	}
}
