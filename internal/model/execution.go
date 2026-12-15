package model

import (
	"errors"
	"slices"
)

// OS requirements select the kind of checkout to ship. Placement decides
// which eligible machine runs it and whether that machine uses a VM.
func MacFeature(f string) bool {
	switch f {
	case "darwin", "macos", "xcode", "ios-simulator", "metal":
		return true
	}
	return false
}

func (n Needs) Mac() bool {
	return slices.ContainsFunc(n.Features, MacFeature) || slices.Contains(n.Features, "macos-native") || slices.Contains(n.Features, "macos-vm")
}

const WindowsNative = "windows-native"

func (n Needs) Windows() bool {
	return slices.Contains(n.Features, "windows") || slices.Contains(n.Features, "windows-vm") || n.NativeWindows()
}

func (n Needs) NativeWindows() bool { return slices.Contains(n.Features, WindowsNative) }

// RequiresWindowsVM applies to Windows jobs. Explicit native execution
// skips the project's guest setup, even on a host that also offers VMs.
func (n Needs) RequiresWindowsVM(declared bool) bool {
	return !n.NativeWindows() && (declared || slices.Contains(n.Features, "windows-vm"))
}

func (n Needs) LinuxHost() bool {
	return slices.Contains(n.Features, "linux-native") || slices.Contains(n.Features, "linux-sandbox")
}

// The macOS MXC profile does not expose a Metal device.
func (n Needs) Metal() bool { return slices.Contains(n.Features, "metal") }

func (n Needs) Sandbox() bool { return slices.Contains(n.Features, "mxc") }

// LocalMismatch checks the host OS. A worker can also advertise guest
// platforms, but --here never enters a guest.
func (j Job) LocalMismatch(host string) string {
	if !j.Here || host == "" {
		return ""
	}
	n := j.Needs
	if n.Windows() && host != "windows" || n.Mac() && host != "darwin" || slices.Contains(n.Features, "linux") && host != "linux" {
		return "--here runs directly on " + host + ". Drop --here to run on the requested operating system"
	}
	return ""
}

// ResolveExecution turns the policy into ordinary placement constraints.
// These travel with the job through retries, dedupe and worker dispatch.
func (j *Job) ResolveExecution() error {
	n := &j.Needs
	add := func(f string) {
		if !slices.Contains(n.Features, f) {
			n.Features = append(n.Features, f)
		}
	}
	switch j.Isolation {
	case "", "auto":
		j.Isolation = ""
	case "isolated":
		if n.Mac() {
			add("macos-vm")
		} else if n.Windows() {
			add("windows-vm")
		} else if n.LinuxHost() || n.Sandbox() {
			return errors.New("isolated portable jobs require a project image")
		}
	case "native", "sandbox":
		if j.Isolation == "sandbox" {
			add("mxc")
		}
		switch {
		case n.Mac():
			add("macos-native")
		case n.Windows():
			add(WindowsNative)
		case n.Sandbox():
			add("linux-sandbox")
		default:
			add("linux-native")
		}
	default:
		return errors.New("isolation must be auto, native, isolated or sandbox")
	}
	if n.Sandbox() && n.Metal() {
		return errors.New("MXC cannot access Metal. Use auto with a configured macOS VM")
	}
	if n.Sandbox() && j.Isolation != "sandbox" {
		return errors.New("use --isolation sandbox to request MXC")
	}
	if j.Here && (j.Isolation != "" || n.LinuxHost() || slices.Contains(n.Features, "macos-vm")) {
		return errors.New("--here cannot provide a shipped execution environment")
	}
	if n.Mac() && n.Windows() || n.LinuxHost() && (n.Mac() || n.Windows()) {
		return errors.New("choose one target operating system")
	}
	if slices.Contains(n.Features, "macos-native") && slices.Contains(n.Features, "macos-vm") {
		return errors.New("choose either native macOS or a macOS VM")
	}
	if slices.Contains(n.Features, "linux-sandbox") != n.Sandbox() && n.LinuxHost() {
		return errors.New("Linux sandbox jobs require --isolation sandbox")
	}
	if slices.Contains(j.Needs.Features, "windows-vm") {
		if j.Needs.NativeWindows() {
			return errors.New("windows-native and windows-vm conflict, choose one Windows environment")
		}
		if j.Here {
			return errors.New("--here runs in place, remove it to request a Windows VM")
		}
	}
	return nil
}

// WindowsJob includes both native and virtualized Windows checkouts.
func (j Job) WindowsJob() bool {
	return !j.Here && j.Container == nil && j.Needs.Windows()
}

// Execution describes the selected environment using the recorded attempt.
// Do not guess from today's machine settings or from the command output.
func (j Job) Execution() string {
	switch {
	case j.Machine == "":
		return "" // never placed
	case j.Here:
		return "local checkout"
	case j.Needs.Sandbox():
		return "MXC sandbox"
	case j.Needs.LinuxHost():
		return "native Linux"
	case j.Container != nil:
		label := "container"
		if j.Container.Source != "" {
			label += " from " + j.Container.Source
		}
		if j.VM != "" {
			label += " in " + j.VM
		}
		return label
	case j.VM != "":
		return j.VM
	case j.SnapshotRef == "":
		return ""
	case j.Needs.Mac():
		return "native macOS"
	case j.Needs.Windows():
		return "native Windows"
	}
	return ""
}
