package main

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"time"

	"takt.now/takt/internal/scratch"
)

// takt gc removes the scratch folders of agent sessions long over (the
// session hook gives each session one), and says which it kept because a
// checkout in them holds work that is on no remote.

func defineGCFlags(fs *flag.FlagSet) (dry, quiet, asJSON *bool) {
	dry = fs.Bool("dry-run", false, "Say what would go, and remove nothing")
	quiet = fs.Bool("quiet", false, "Print nothing")
	asJSON = defineJSONFlag(fs)
	return
}

func runGC(args []string) {
	fs := newFlags("gc")
	dry, quiet, asJSON := defineGCFlags(fs)
	parseFlags("gc", fs, args)
	noArgs("gc", fs.Args())
	root := scratch.Root(os.Getenv)
	swept := scratch.Sweep(root, time.Now(), *dry)
	switch {
	case *quiet:
	case *asJSON:
		if swept == nil {
			swept = []scratch.Swept{}
		}
		printJSON(struct {
			Root    string          `json:"root"`
			DryRun  bool            `json:"dry_run"`
			Folders []scratch.Swept `json:"folders"`
		}{root, *dry, swept})
	default:
		removed := "removed"
		if *dry {
			removed = "would remove"
		}
		n := 0
		for _, s := range swept {
			if s.Removed {
				n++
				fmt.Printf("takt: %s %s\n", removed, s.Dir)
			} else {
				fmt.Printf("takt: kept %s: %s\n", s.Dir, s.Kept)
			}
		}
		if len(swept) == 0 {
			fmt.Println("takt: nothing to remove: no session's scratch folder in " + root + " is past its time")
		}
	}
}

// sweepScratch starts takt gc --quiet on its own, so the session hook
// that calls it doesn't wait for folders of many gigabytes to go.
func sweepScratch() {
	exe, err := os.Executable()
	if err != nil {
		return
	}
	cmd := exec.Command(exe, "gc", "--quiet")
	detach(cmd)
	if cmd.Start() == nil {
		_ = cmd.Process.Release()
	}
}

// hookAgent is the coding agent that runs the session hook. Its pid is 0
// where it can't be told (no /proc): the session's folder then goes by
// when the session last ran a command.
func hookAgent() (string, int) { return agentAncestor() }
