package install

import (
	"fmt"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"runtime"
	"strings"
)

const herdrLabel = "now.takt.herdr"

func herdrSchedule(home string) string {
	switch runtime.GOOS {
	case "darwin":
		return filepath.Join(home, "Library", "LaunchAgents", herdrLabel+".plist")
	default:
		dir, _ := userUnitDir(home)
		return filepath.Join(dir, "takt-herdr.timer")
	}
}

func herdrTaskName() string {
	if u, err := user.Current(); err == nil {
		return herdrLabel + "-" + u.Uid
	}
	return herdrLabel
}

func HerdrScheduled(home string) bool {
	if runtime.GOOS == "windows" {
		return exec.Command("schtasks.exe", "/Query", "/TN", herdrTaskName()).Run() == nil
	}
	_, err := os.Stat(herdrSchedule(home))
	return err == nil
}

func scheduleCommand(program string, args ...string) error {
	cmd := exec.Command(program, args...)
	// The system installer's sudo login shell can lack the user bus path.
	if runtime.GOOS == "linux" && os.Getenv("XDG_RUNTIME_DIR") == "" {
		cmd.Env = append(os.Environ(), fmt.Sprintf("XDG_RUNTIME_DIR=/run/user/%d", os.Getuid()))
	}
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("%s: %w: %s", program, err, strings.TrimSpace(string(out)))
	}
	return nil
}

// Remove the sync timer installed by earlier development versions.
func UnscheduleHerdr(home string) error {
	if !HerdrScheduled(home) {
		return nil
	}
	path := herdrSchedule(home)
	switch runtime.GOOS {
	case "linux":
		if err := scheduleCommand("systemctl", "--user", "disable", "--now", "takt-herdr.timer"); err != nil {
			return err
		}
		if err := scheduleCommand("systemctl", "--user", "stop", "takt-herdr.service"); err != nil {
			return err
		}
		if err := os.Remove(filepath.Join(filepath.Dir(path), "takt-herdr.service")); err != nil && !os.IsNotExist(err) {
			return err
		}
		defer scheduleCommand("systemctl", "--user", "daemon-reload")
	case "darwin":
		_ = exec.Command("launchctl", "bootout", fmt.Sprintf("gui/%d/%s", os.Getuid(), herdrLabel)).Run()
	case "windows":
		return scheduleCommand("schtasks.exe", "/Delete", "/TN", herdrTaskName(), "/F")
	}
	return os.Remove(path)
}
