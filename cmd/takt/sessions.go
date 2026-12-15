package main

import (
	"fmt"
	"os"
	"strconv"

	"takt.now/takt/internal/scratch"
	"takt.now/takt/internal/sessions"
)

func runSessions(args []string) {
	fs := newFlags("sessions")
	jsonOutput := defineJSONFlag(fs)
	parseFlags("sessions", fs, args)
	noArgs("sessions", fs.Args())
	rows, err := sessions.List(scratch.Root(os.Getenv))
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
