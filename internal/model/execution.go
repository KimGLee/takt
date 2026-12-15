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

func (n Needs) Mac() bool { return slices.ContainsFunc(n.Features, MacFeature) }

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

// CheckExecution rejects contradictory boundaries before shipment and
// before any client can consider offline execution.
func (j Job) CheckExecution() error {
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
