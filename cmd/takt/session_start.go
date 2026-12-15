package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"takt.now/takt/internal/scratch"
)

// Set up scratch before the agent starts. This covers programs without a
// SessionStart hook and commands whose parent cannot import hook variables.
func startScratch(id, name, account string) (bool, error) {
	if os.Getenv("TAKT_SCRATCH") == "off" || os.Getenv("TAKT_JOB_ID") != "" {
		return false, nil
	}
	root := scratch.Root(os.Getenv)
	if root == "" {
		return false, fmt.Errorf("no user cache directory")
	}
	root, err := filepath.Abs(root)
	if err != nil {
		return false, err
	}
	cwd, _ := os.Getwd()
	dir, err := scratch.Open(root, scratch.Session{ID: id, Agent: name, PID: os.Getpid(), Cwd: cwd, Account: account}, time.Now())
	if err != nil {
		return false, err
	}
	// A changing cwd or a profile-specific cache must not move this session.
	for key, value := range map[string]string{"TAKT_SCRATCH_DIR": root, "TAKT_SCRATCH": dir, "TMPDIR": dir, "TEMP": dir, "TMP": dir} {
		if err := os.Setenv(key, value); err != nil {
			return false, err
		}
	}
	return true, nil
}

func agentName(name, command string) string {
	if name != "" {
		return name
	}
	return strings.TrimSuffix(strings.ToLower(filepath.Base(command)), ".exe")
}
