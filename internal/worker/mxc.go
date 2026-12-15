package worker

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// The worker owner supplies an absolute path. Never resolve a helper from
// the checkout or a job's PATH. Probe again at dispatch after placement.
func mxcHelper(ctx context.Context) (string, error) {
	path := os.Getenv("TAKT_MXC")
	if !filepath.IsAbs(path) {
		return "", fmt.Errorf("MXC requires an absolute TAKT_MXC helper path on this worker")
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	output, err := exec.CommandContext(ctx, path, "--probe").Output()
	if err != nil {
		return "", fmt.Errorf("MXC isolation probe: %w", err)
	}
	if strings.TrimSpace(string(output)) != "takt-mxc-v1" {
		return "", fmt.Errorf("unsupported MXC helper version")
	}
	return path, nil
}

func (req ExecRequest) sandboxInput(root string) []byte {
	// Job data goes to the guest on stdin, never to the helper's loader.
	env := append([]string{}, req.Env...)
	if runtime.GOOS != "windows" {
		env = append(env, "HOME="+root, "TMPDIR="+root)
		if !envHas(env, "PATH") {
			env = append(env, "PATH=/usr/local/bin:/usr/bin:/bin:/opt/homebrew/bin")
		}
	}
	timeout := req.TimeoutSec
	if timeout <= 0 {
		timeout = 3600
	}
	b, _ := json.Marshal(map[string]any{"version": 1, "root": root, "objects": req.sandboxObjects, "dir": req.WorkDir, "command": req.Command, "timeout": timeout, "env": env})
	return b
}
