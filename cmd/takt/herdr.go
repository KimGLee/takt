package main

import (
	"fmt"
	"os"
	"os/exec"

	"takt.now/takt/extensions/herdr/desktop"
	"takt.now/takt/internal/install"
	"takt.now/takt/internal/worker"
)

func runHerdr(args []string) {
	if len(args) == 0 || args[0] != "setup" {
		fatal(usageErr("herdr", "use setup"))
	}
	noArgs("herdr setup", args[1:])
	home := userHome()
	if err := desktop.Ensure(home); err != nil {
		fmt.Fprintln(os.Stderr, "takt: Herdr desktop:", err)
	}
	if err := install.InstallLaunchers(home, worker.AgentProgram()); err != nil {
		fatal(err)
	}
	fmt.Println("Open a new Herdr terminal and start an agent as usual.")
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
	c := check{Section: "agents", Name: "Herdr", Status: checkInfo, Message: "optional, not installed"}
	_, core := exec.LookPath("hc")
	_, tui := exec.LookPath("herdr")
	if install.LaunchersInstalled(home) {
		c.Status = checkOK
		c.Message = "agent launchers ready for Herdr TUI and Core"
	} else if core == nil || tui == nil {
		c.Message = "agent launchers missing"
		c.Fix = "takt herdr setup"
	}
	return c
}
