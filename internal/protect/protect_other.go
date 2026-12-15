//go:build darwin || windows

package protect

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

func HasSystemdUser() bool { return false }

// No global setup on macOS and Windows. Only a successful attachment
// can report a protected session.
func EnsureSlices() (Result, error) {
	return Result{OS: runtime.GOOS, Message: "Takt applies a memory cap to each agent session at launch"}, nil
}

func RunAgent(name, memHigh, memMax string, cmdArgs []string) error {
	if len(cmdArgs) == 0 {
		return fmt.Errorf("missing command")
	}
	bin, err := exec.LookPath(cmdArgs[0])
	if err != nil {
		return err
	}
	if memHigh != "" {
		return fmt.Errorf("--mem-high needs a Linux systemd scope. Use --mem-max to cap this session")
	}
	if name == "" {
		name = filepath.Base(bin)
	}
	_, err = attach(os.Getpid(), name, memMax)
	if err != nil {
		return fmt.Errorf("protect %s: %w", name, err)
	}
	return launch(bin, cmdArgs)
}

// ProtectSelf never guesses at an unknown shell or terminal server. A hook
// may run under a shell and a launcher may already cover an interpreter.
func ProtectSelf(callerPID int) (Result, error) {
	if callerPID <= 0 {
		callerPID = os.Getppid()
	}
	parents, err := processes()
	if err != nil {
		return Result{}, err
	}
	existing := func(pid int, name string) Result {
		return Result{OS: runtime.GOOS, AgentPID: pid, AgentName: name, Protected: true, AlreadyProtected: true, Message: "this agent session already has a memory cap"}
	}
	agent := 0
	for pid, depth := callerPID, 0; pid > 1 && depth < 16; depth++ {
		p, ok := parents[pid]
		if !ok {
			break
		}
		if SessionProtected(pid) {
			return existing(pid, p.name), nil
		}
		if isKnownAgent(strings.TrimSuffix(strings.ToLower(p.name), ".exe")) {
			// On Windows the launcher remains the owner of the Job Object.
			// Do not nest the session in a second job with a smaller default cap.
			if runtime.GOOS == "windows" && SessionProtected(p.parent) {
				return existing(p.parent, p.name), nil
			}
			agent = pid
			break
		}
		pid = p.parent
	}
	if agent == 0 {
		return Result{OS: runtime.GOOS, Message: "no recognized agent ancestor. Start the session with takt agent -- COMMAND"}, nil
	}
	return attach(agent, parents[agent].name, "")
}

type process struct {
	parent int
	name   string
	start  int64
}

func attach(pid int, name, memMax string) (Result, error) {
	r := Result{OS: runtime.GOOS, AgentPID: pid, AgentName: name}
	total := memoryMB()
	limit, err := sessionBytes(total, memMax)
	if err != nil {
		return r, err
	}
	if err = applyLimit(pid, limit); err != nil {
		return r, err
	}
	r.Protected = true
	r.MemoryMax = fmt.Sprintf("%d", limit)
	r.Message = fmt.Sprintf("protected %s session (pid %d), memory cap %d MiB", name, pid, limit>>20)
	return r, nil
}
