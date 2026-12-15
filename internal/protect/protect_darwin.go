package protect

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/unix"

	"takt.now/takt/internal/darwinproc"
)

func memoryMB() int {
	n, _ := unix.SysctlUint64("hw.memsize")
	return int(n >> 20)
}

func launch(bin string, args []string) error { return syscall.Exec(bin, args, os.Environ()) }

func processes() (map[int]process, error) {
	all, err := unix.SysctlKinfoProcSlice("kern.proc.all")
	if err != nil {
		return nil, err
	}
	ps := make(map[int]process, len(all))
	for i := range all {
		k := &all[i]
		ps[int(k.Proc.P_pid)] = process{parent: int(k.Eproc.Ppid), name: unix.ByteSliceToString(k.Proc.P_comm[:]), start: k.Proc.P_starttime.Nano()}
	}
	return ps, nil
}

func identity(pid int) (int64, error) {
	p, err := unix.SysctlKinfoProc("kern.proc.pid", pid)
	if err != nil {
		return 0, err
	}
	return p.Proc.P_starttime.Nano(), nil
}

func marker(pid int) (string, error) {
	dir, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	start, err := identity(pid)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "takt", "guards", fmt.Sprintf("%d-%d", pid, start)), nil
}

// A marker is live only while a guard has the file locked and the process
// still has the same start time. A stale PID or a crashed guard never counts.
func SessionProtected(pid int) bool {
	path, err := marker(pid)
	if err != nil {
		return false
	}
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	return errors.Is(unix.Flock(int(f.Fd()), unix.LOCK_SH|unix.LOCK_NB), unix.EWOULDBLOCK)
}

// A separate session keeps the watcher out of the agent's foreground
// process group. Its stdout is only the startup acknowledgement. It never
// holds open an agent's pipes, changes its terminal or intercepts signals.
func applyLimit(pid int, limit uint64) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	c := exec.Command(exe, "protect", "--watch-session", strconv.Itoa(pid), strconv.FormatUint(limit, 10))
	// Do not retain the agent's login credentials in a long-lived watcher.
	c.Env = []string{"HOME=" + os.Getenv("HOME")}
	c.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	output, err := c.StdoutPipe()
	if err != nil {
		return err
	}
	defer output.Close()
	if err = c.Start(); err != nil {
		return err
	}
	line, err := bufio.NewReader(output).ReadString('\n')
	if err != nil || line != "ready\n" {
		_ = c.Wait()
		return fmt.Errorf("start session memory watcher: %s", strings.TrimSpace(line))
	}
	return c.Process.Release()
}

// WatchSession is the private half of applyLimit. Accept only the launching
// Takt process or a recognized agent in its ancestry, never an arbitrary PID.
func WatchSession(args []string) {
	err := watch(args)
	if err != nil {
		fmt.Println(err)
	}
}

func watch(args []string) error {
	if len(args) != 2 {
		return fmt.Errorf("invalid watcher arguments")
	}
	pid, err := strconv.Atoi(args[0])
	if err != nil || pid <= 1 {
		return fmt.Errorf("invalid agent PID")
	}
	limit, err := strconv.ParseUint(args[1], 10, 63)
	if err != nil || limit == 0 {
		return fmt.Errorf("invalid agent memory cap")
	}
	ps, err := processes()
	if err != nil {
		return err
	}
	parent := os.Getppid()
	if parent <= 1 || ps[parent].name != ps[os.Getpid()].name {
		return fmt.Errorf("expected a Takt launcher")
	}
	if pid != parent && (!isKnownAgent(ps[pid].name) || !below(ps, parent, pid)) {
		return fmt.Errorf("agent is no longer an ancestor")
	}
	root := ps[pid]
	if _, ok := darwinproc.FootprintKB(pid); !ok {
		return fmt.Errorf("cannot read agent memory footprint")
	}
	path, err := marker(pid)
	if err != nil {
		return err
	}
	if err = os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return err
	}
	defer f.Close()
	if err = unix.Flock(int(f.Fd()), unix.LOCK_EX|unix.LOCK_NB); err != nil {
		if errors.Is(err, unix.EWOULDBLOCK) {
			fmt.Println("ready")
			return nil
		}
		return err
	}
	defer os.Remove(path)
	fmt.Println("ready")
	os.Stdout.Close()
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for range tick.C {
		ps, err := processes()
		if err != nil {
			continue
		}
		if current, ok := ps[pid]; !ok || root.start != current.start {
			return nil
		}
		victim := overLimit(ps, pid, os.Getpid(), limit, darwinproc.FootprintKB)
		if victim != 0 {
			// Revalidate both process identities and the relationship before
			// signaling exactly one PID. A detached process no longer belongs here.
			current, err := processes()
			if err == nil && current[pid].start == root.start && current[victim].start == ps[victim].start && below(current, victim, pid) {
				_ = unix.Kill(victim, unix.SIGKILL)
			}
		}
	}
	return nil
}

// SessionMemory includes the foreground process and all attached descendants.
func SessionMemory(pid int) uint64 {
	if pid <= 1 {
		return 0
	}
	ps, err := processes()
	if err != nil {
		return 0
	}
	var total uint64
	for p := range ps {
		if below(ps, p, pid) {
			if kb, ok := darwinproc.FootprintKB(p); ok && kb > 0 {
				total += uint64(kb) << 10
			}
		}
	}
	return total
}
