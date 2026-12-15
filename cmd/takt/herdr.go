package main

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"

	"takt.now/takt/internal/install"
	"takt.now/takt/internal/worker"
)

func defineHerdrSetupFlags(fs *flag.FlagSet) *string {
	return fs.String("templates", "", "Write to this Herdr Core templates directory")
}

func herdrConfig(home string) string {
	config := os.Getenv("XDG_CONFIG_HOME")
	if runtime.GOOS == "windows" {
		config, _ = os.UserConfigDir()
	}
	if !filepath.IsAbs(config) {
		config = filepath.Join(home, ".config")
	}
	return filepath.Join(config, "herdr-core")
}

func runHerdr(args []string) {
	home := userHome()
	if len(args) == 0 || args[0] != "setup" {
		fatal(usageErr("herdr", "use setup"))
	}
	fs := newFlags("herdr setup")
	dir := defineHerdrSetupFlags(fs)
	parseFlags("herdr setup", fs, args[1:])
	noArgs("herdr setup", fs.Args())
	if *dir == "" {
		*dir = filepath.Join(herdrConfig(home), "templates")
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

	if err := install.UnscheduleHerdr(home); err != nil {
		fmt.Fprintln(os.Stderr, "takt:", err)
	}
}

func herdrCheck(home string) check {
	c := check{Section: "agents", Name: "Herdr Core", Status: checkInfo, Message: "optional, not installed"}
	if _, err := exec.LookPath("hc"); err != nil {
		return c
	}
	c.Status = checkOK
	c.Message = "templates installed"
	for _, name := range []string{"takt-claude", "takt-codex"} {
		if info, err := os.Stat(filepath.Join(herdrConfig(home), "templates", name+".md")); err != nil || !info.Mode().IsRegular() {
			c.Status = checkInfo
			c.Message = "installed, missing " + name + " template"
			c.Fix = "takt herdr setup"
			break
		}
	}
	return c
}
