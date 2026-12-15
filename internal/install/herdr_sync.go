package install

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"runtime"
	"strings"

	"takt.now/takt/internal/launchd"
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

// ScheduleHerdr runs as the desktop user. The worker's service account has
// neither the user's SSH identity nor access to their Herdr Core.
func ScheduleHerdr(home, exe, hc string) error {
	path := herdrSchedule(home)
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	// Don't persist the installer's PATH, which may contain a checkout or ".".
	binPath := filepath.Dir(exe) + ":" + filepath.Dir(hc) + ":/usr/local/bin:/usr/bin:/bin"
	switch runtime.GOOS {
	case "linux":
		quote := strings.NewReplacer("%", "%%", `\`, `\\`, `"`, `\"`, "\n", `\n`, "\r", `\r`).Replace
		service := fmt.Sprintf(`[Unit]
Description=Sync Herdr Core with this user's Takt fleet
[Service]
Type=oneshot
Environment="PATH=%s"
ExecStart=:"%s" herdr sync
TimeoutStartSec=3min
`, quote(binPath), quote(exe))
		if err := os.WriteFile(filepath.Join(filepath.Dir(path), "takt-herdr.service"), []byte(service), 0600); err != nil {
			return err
		}
		if err := os.WriteFile(path, []byte(`[Timer]
OnStartupSec=1min
OnUnitInactiveSec=2min
[Install]
WantedBy=timers.target
`), 0600); err != nil {
			return err
		}
		if err := scheduleCommand("systemctl", "--user", "daemon-reload"); err != nil {
			return err
		}
		return scheduleCommand("systemctl", "--user", "enable", "--now", "takt-herdr.timer")
	case "darwin":
		escape := func(value string) string {
			var b bytes.Buffer
			_ = xml.EscapeText(&b, []byte(value))
			return b.String()
		}
		plist := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<plist version="1.0"><dict>
<key>Label</key><string>%s</string>
<key>ProgramArguments</key><array><string>%s</string><string>herdr</string><string>sync</string></array>
<key>EnvironmentVariables</key><dict><key>PATH</key><string>%s</string></dict>
<key>StartInterval</key><integer>120</integer>
</dict></plist>
`, herdrLabel, escape(exe), escape(binPath))
		if err := os.WriteFile(path, []byte(plist), 0600); err != nil {
			return err
		}
		return launchd.Reload(fmt.Sprintf("gui/%d", os.Getuid()), herdrLabel, path)
	}
	return fmt.Errorf("use takt herdr sync manually on %s", runtime.GOOS)
}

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
