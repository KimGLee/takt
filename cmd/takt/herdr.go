package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"runtime"

	"takt.now/takt/internal/install"
	"takt.now/takt/internal/worker"
)

func defineHerdrSetupFlags(fs *flag.FlagSet) *string {
	return fs.String("templates", "", "Write to this Herdr Core templates directory")
}

func runHerdr(args []string) {
	if len(args) == 0 || args[0] != "setup" {
		fatal(usageErr("herdr", "use takt herdr setup"))
	}
	fs := newFlags("herdr setup")
	dir := defineHerdrSetupFlags(fs)
	parseFlags("herdr setup", fs, args[1:])
	noArgs("herdr setup", fs.Args())
	home := userHome()
	if *dir == "" {
		config := os.Getenv("XDG_CONFIG_HOME")
		if runtime.GOOS == "windows" {
			var err error
			config, err = os.UserConfigDir()
			if err != nil {
				fatal(err)
			}
		} else if !filepath.IsAbs(config) {
			config = filepath.Join(home, ".config")
		}
		*dir = filepath.Join(config, "herdr-core", "templates")
	}
	installed, existing, err := install.HerdrTemplates(*dir)
	for _, path := range installed {
		fmt.Println("Installed Herdr Core template " + tilde(home, path))
	}
	for _, path := range existing {
		fmt.Println("Found existing Herdr Core template " + tilde(home, path))
	}
	if err != nil {
		fatal(err)
	}
	written, notes := install.InstallHooks(home, worker.AgentProgram(), []string{"claude", "codex"})
	for _, path := range written {
		fmt.Println("Installed Takt session hooks in " + tilde(home, path))
	}
	for _, note := range notes {
		fmt.Println("takt: " + note)
	}
	fmt.Println("Start a new terminal with hc run --bg --keep takt-claude or hc run --bg --keep takt-codex.")
}
