package main

import (
	"fmt"

	panel "takt.now/takt/extensions/herdr"
)

func runPanel(stateDir string, args []string) {
	fs := newFlags("panel")
	json := defineJSONFlag(fs)
	demo := fs.Bool("demo", false, "Show synthetic data and disable account changes")
	parseFlags("panel", fs, args)
	view := "accounts"
	if fs.NArg() != 0 {
		view = fs.Arg(0)
	}
	switch view {
	case "install", "uninstall":
		if *json || *demo || fs.NArg() > 2 || (fs.NArg() == 2 && fs.Arg(1) != "desktop" && fs.Arg(1) != "tui") {
			fatal(usageErr("panel", "choose desktop or tui, or omit the target for both"))
		}
		if err := panel.Configure(fs.Arg(1), view == "install"); err != nil {
			fatal(err)
		}
	case "accounts", "agents", "fleet":
		if fs.NArg() > 1 {
			fatal(usageErr("panel", "choose one view"))
		}
		if err := panel.Run(stateDir, view, *demo, *json); err != nil {
			fatal(err)
		}
	default:
		fatal(usageErr("panel", fmt.Sprintf("unknown view %q", view)))
	}
}
