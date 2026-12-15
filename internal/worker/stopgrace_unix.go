//go:build !windows

package worker

import (
	"syscall"
	"time"
)

// termThenKill sends pid (a process group when negative) TERM, and KILL
// StopGrace later if it is still there, so a job's traps and cleanup run
// before it is killed.
func termThenKill(pid int) error {
	return termThenKillAfter(pid, StopGrace)
}

func termThenKillAfter(pid int, grace time.Duration) error {
	err := syscall.Kill(pid, syscall.SIGTERM)
	go func() {
		deadline := time.Now().Add(grace)
		for time.Now().Before(deadline) {
			if syscall.Kill(pid, 0) != nil {
				return // gone
			}
			time.Sleep(100 * time.Millisecond)
		}
		_ = syscall.Kill(pid, syscall.SIGKILL)
	}()
	return err
}
