package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"

	"takt.now/takt/internal/coord"
	"takt.now/takt/internal/filelock"
	"takt.now/takt/internal/herdr"
	"takt.now/takt/internal/install"
	"takt.now/takt/internal/worker"
)

func defineHerdrSetupFlags(fs *flag.FlagSet) (*string, *bool) {
	return fs.String("templates", "", "Write to this Herdr Core templates directory"), fs.Bool("sync", false, "Keep permitted fleet machines in Herdr Core using SSH")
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

func syncHerdr(stateDir string, apply, clear bool) error {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	if apply {
		unlock, err := filelock.Lock(filepath.Join(herdrConfig(userHome()), "takt.lock"))
		if err != nil {
			return err
		}
		defer unlock()
	}
	targets := map[string]bool{}
	if !clear {
		fetch, stop := context.WithTimeout(ctx, 5*time.Second)
		defer stop()
		var err error
		targets, err = coord.NewClient(stateDir).HerdrTargets(fetch)
		if err != nil {
			return fmt.Errorf("read permitted machines from the coordinator: %w", err)
		}
	}
	return herdr.Reconcile(ctx, targets, apply)
}

func runHerdr(stateDir string, args []string) {
	home := userHome()
	if len(args) == 1 && (args[0] == "sync" || args[0] == "unsync") {
		clear := args[0] == "unsync"
		if clear {
			if err := install.UnscheduleHerdr(home); err != nil {
				fatal(err)
			}
		}
		if _, err := exec.LookPath("hc"); err != nil && clear {
			fmt.Println("Stopped sync. Install hc and run takt herdr unsync again to remove machine entries.")
			return
		}
		if err := syncHerdr(stateDir, true, clear); err != nil {
			fatal(err)
		}
		if clear {
			fmt.Println("Stopped sync and removed Takt's Herdr Core machine entries.")
		} else {
			fmt.Println("Herdr Core machines match this machine's SSH grants.")
		}
		return
	}
	if len(args) == 0 || args[0] != "setup" {
		fatal(usageErr("herdr", "use setup, sync or unsync"))
	}
	fs := newFlags("herdr setup")
	dir, syncFleet := defineHerdrSetupFlags(fs)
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

	hc, err := exec.LookPath("hc")
	if err != nil {
		msg := "install hc from https://github.com/herdrdev/herdr-core and put it on your PATH"
		if *syncFleet {
			fatal(fmt.Errorf("%s, then run takt herdr setup --sync", msg))
		}
		fmt.Println("takt: " + msg)
		return
	}
	fmt.Println("Start a new terminal with hc run --bg --keep takt-claude or hc run --bg --keep takt-codex.")
	if *syncFleet {
		exe, err := os.Executable()
		if err != nil {
			fatal(err)
		}
		if runtime.GOOS == "windows" {
			fmt.Println("To enable sync every two minutes, run this line in PowerShell as your login user.")
			fmt.Println(install.WindowsHerdrTask(filepath.Dir(exe)))
			return
		}
		if err := install.ScheduleHerdr(home, exe, hc); err != nil {
			fatal(fmt.Errorf("schedule Herdr Core sync: %w (run takt herdr sync manually)", err))
		}
		fmt.Println("Takt will sync permitted machines every two minutes while you are logged in.")
		if err := syncHerdr(stateDir, true, false); err != nil {
			fatal(fmt.Errorf("sync will retry: %w", err))
		}
	}
}

func herdrCheck(home, stateDir string) check {
	c := check{Section: "agents", Name: "Herdr Core", Status: checkInfo, Message: "optional, not installed"}
	scheduled := install.HerdrScheduled(home)
	if _, err := exec.LookPath("hc"); err != nil {
		if scheduled {
			c.Status = checkWarning
			c.Fix = "Install Herdr Core (hc) or stop sync with takt herdr unsync"
			c.Message = "scheduled sync cannot find hc"
		}
		return c
	}
	c.Status = checkOK
	c.Message = "installed, fleet sync off"
	for _, name := range []string{"takt-claude", "takt-codex"} {
		if info, err := os.Stat(filepath.Join(herdrConfig(home), "templates", name+".md")); err != nil || !info.Mode().IsRegular() {
			c.Status = checkInfo
			c.Message = "installed, missing " + name + " template"
			c.Fix = "takt herdr setup"
			break
		}
	}
	if scheduled {
		if err := syncHerdr(stateDir, false, false); err != nil {
			c.Status = checkWarning
			c.Message = err.Error()
			c.Fix = "Check SSH access and run takt herdr sync"
		} else if c.Status == checkOK {
			c.Message = "templates installed, machines match SSH grants"
		}
	}
	return c
}
