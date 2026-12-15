package main

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"takt.now/takt/internal/protect"
)

func runProtect(args []string) {
	if len(args) > 0 && args[0] == "--watch-session" {
		protect.WatchSession(args[1:])
		return
	}
	fs := newFlags("protect")
	self := defineProtectFlags(fs)
	parseFlags("protect", fs, args)
	noArgs("protect", fs.Args())
	if !*self {
		fatal(usageErr("protect", "say which session: --self"))
	}
	res, err := protect.ProtectSelf(os.Getppid())
	if err != nil {
		fatal(err)
	}
	fmt.Println(res.Message)
}

func runAgent(args []string) {
	fs := newFlags("agent")
	o := defineAgentFlags(fs)
	parseFlags("agent", fs, args)
	name, memHigh, memMax := o.name, o.memHigh, o.memMax

	cmdArgs := fs.Args()
	if len(cmdArgs) == 0 {
		fatal(usageErr("agent", "give the agent's command after --"))
	}
	if *o.herdr {
		if err := startHerdrAgent(o, cmdArgs); err != nil {
			fatal(err)
		}
		return
	}
	// Link sibling MCP and CLI processes, including on systems without /proc.
	os.Setenv("TAKT_AGENT_SESSION", rand.Text())
	if err := protect.RunAgent(*name, *memHigh, *memMax, cmdArgs); err != nil {
		fatal(err)
	}
}

// startHerdrAgent starts exactly once. An attach failure must never launch a
// second copy of the user's agent, which could be editing the same files.
func startHerdrAgent(o *agentOptions, argv []string) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	args := []string{"run", "--bg", "--keep", "--json", "--", exe, "agent"}
	for _, opt := range []struct{ name, value string }{{"name", *o.name}, {"mem-high", *o.memHigh}, {"mem-max", *o.memMax}} {
		if opt.value != "" {
			args = append(args, "--"+opt.name+"="+opt.value)
		}
	}
	args = append(args, "--")
	// Keep Codex commands inside the terminal's Takt scope.
	if name := strings.TrimSuffix(filepath.Base(argv[0]), ".exe"); strings.EqualFold(name, "codex") && !slices.Contains(argv, "--no-daemon") {
		argv = slices.Insert(slices.Clone(argv), 1, "--no-daemon")
	}
	cmd := exec.Command("hc", append(args, argv...)...)
	cmd.Stderr = os.Stderr
	data, err := cmd.Output()
	if err != nil {
		return fmt.Errorf("start Herdr Core terminal: %w", err)
	}
	var terminal struct{ Address string }
	if err := json.Unmarshal(data, &terminal); err != nil || terminal.Address == "" {
		return fmt.Errorf("Herdr Core returned no address, check hc ls before retrying")
	}
	if !stdinIsTerminal() || !stdoutIsTerminal() {
		fmt.Println(terminal.Address)
		return nil
	}
	fmt.Fprintln(os.Stderr, "Reconnect with hc attach "+terminal.Address)
	attach := exec.Command("hc", "attach", terminal.Address)
	attach.Stdin, attach.Stdout, attach.Stderr = os.Stdin, os.Stdout, os.Stderr
	return attach.Run()
}
