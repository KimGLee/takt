package install

import (
	"fmt"
	"strings"
)

// On Windows, takt.exe never registers a program to run at logon: that is
// what malware does to stay on a machine, and Windows Defender quarantines
// a program that does it. takt setup prints the PowerShell line that
// registers each per-user Scheduled Task instead, and the person runs it.
// Each task runs takt-worker.exe (takt's windowless build, beside takt.exe),
// which keeps its takt.exe command running with no window.

// WindowsCoordinatorTask is the line that runs the coordinator (takt serve)
// at logon from takt.exe's folder dir, and starts it now.
func WindowsCoordinatorTask(dir string) string {
	return windowsTask(dir, "takt-coordinator", "worker supervise coordinator",
		"Takt coordinator: places the fleet's jobs. takt setup prints how to register it.")
}

// WindowsWorkerTask is the line that runs this machine's worker at logon,
// as the installer the coordinator serves registers it, and starts it now.
func WindowsWorkerTask(dir string) string {
	return windowsTask(dir, "takt-worker", "worker supervise",
		"Takt worker: runs the jobs the coordinator sends. takt remove on the coordinator removes it.")
}

func windowsTask(dir, name, args, about string) string {
	return windowsTriggeredTask(dir, name, args, about, "New-ScheduledTaskTrigger -AtLogOn -User $u")
}

// WindowsHerdrTask is printed for the user to run in PowerShell, like
// the worker task. Use the windowless binary so no console flashes.
func WindowsHerdrTask(dir string) string {
	return windowsTriggeredTask(dir, herdrTaskName(), "herdr sync", "Refresh permitted Takt machines in Herdr Core.",
		"New-ScheduledTaskTrigger -Once -At (Get-Date).AddMinutes(2) -RepetitionInterval (New-TimeSpan -Minutes 2)")
}

func windowsTriggeredTask(dir, name, args, about, trigger string) string {
	q := func(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }
	exe := strings.TrimRight(dir, `\`) + `\takt-worker.exe` // a Windows path, wherever this runs
	return fmt.Sprintf(`$u = [Security.Principal.WindowsIdentity]::GetCurrent().Name; `+
		`Register-ScheduledTask -TaskName %[1]s -Description %[2]s `+
		`-Action (New-ScheduledTaskAction -Execute %[3]s -Argument %[4]s -WorkingDirectory %[5]s) `+
		`-Trigger (%[6]s) `+
		`-Principal (New-ScheduledTaskPrincipal -UserId $u -LogonType Interactive -RunLevel Limited) `+
		`-Settings (New-ScheduledTaskSettingsSet -AllowStartIfOnBatteries -DontStopIfGoingOnBatteries -StartWhenAvailable `+
		`-ExecutionTimeLimit ([TimeSpan]::Zero) -RestartCount 999 -RestartInterval (New-TimeSpan -Minutes 1) -MultipleInstances IgnoreNew) `+
		`-Force | Out-Null; Start-ScheduledTask -TaskName %[1]s`,
		q(name), q(about), q(exe), q(args), q(dir), trigger)
}
