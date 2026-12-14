//go:build !windows

package scratch

import (
	"syscall"
	"time"
)

// processAlive says whether pid is still a process. The pid of a session
// that ended can go to another process: then the folder waits for that
// one to end too, which only delays its removal.
func processAlive(pid int, _ time.Time) bool {
	err := syscall.Kill(pid, 0)
	return err == nil || err == syscall.EPERM
}
