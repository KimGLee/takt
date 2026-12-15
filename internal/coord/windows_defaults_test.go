package coord

import (
	"testing"

	"takt.now/takt/internal/model"
)

func TestNewWorkersDoNotProvisionVMs(t *testing.T) {
	for _, os := range []string{"darwin", "windows"} {
		m := model.Machine{OS: os, Arch: "amd64", Features: []string{os}, WindowsVMHost: &model.HostCheck{}}
		settleCapabilities(&m)
		caps := workerCapabilities(m)
		if caps.LinuxVM == nil || *caps.LinuxVM || caps.WindowsVMs != nil && *caps.WindowsVMs || os == "darwin" && caps.MacOSVMs != nil {
			t.Fatalf("%s unexpectedly provisioned a VM: %+v", os, caps)
		}
	}
}

// Existing Windows installations retain their previous provisioning choice.
func TestLegacyWindowsSetupRetainsVMDefaults(t *testing.T) {
	lacking := model.Machine{Name: "pc", OS: "windows", Arch: "amd64", VMsByDefault: true,
		WindowsVMHost: &model.HostCheck{Missing: "the Windows Hypervisor Platform is on but its hypervisor isn't running"}}
	if migrateWindowsVMs(&lacking) || lacking.WindowsVMs != nil {
		t.Fatalf("decided while it can't run them: %v", lacking.WindowsVMs)
	}
	ready := lacking
	ready.WindowsVMHost = &model.HostCheck{}
	if !migrateWindowsVMs(&ready) || !ready.WindowsVMsOn() {
		t.Fatalf("Windows VMs %v once it can run them", ready.WindowsVMs)
	}
	if !ready.LinuxVMOn() {
		t.Fatal("its Linux VM is off by default")
	}

	// Too little disk for the Windows image: nobody asked for Windows
	// VMs, so they stay undecided (off) rather than warn that the image
	// doesn't fit (seen: 54 GB free on a fresh PC). With room, they come on.
	small := lacking
	small.WindowsVMHost = &model.HostCheck{}
	small.WorkDisk = &model.VMDisk{FreeBytes: 54 << 30, SizeBytes: 127 << 30}
	if migrateWindowsVMs(&small) || small.WindowsVMs != nil {
		t.Fatalf("Windows VMs %v with 54 GB free", small.WindowsVMs)
	}
	small.WorkDisk.FreeBytes = 80 << 30
	if !migrateWindowsVMs(&small) || !small.WindowsVMsOn() {
		t.Fatalf("Windows VMs %v with 80 GB free", small.WindowsVMs)
	}
	if (model.Machine{}).FreeGBForImages() != -1 || (model.Machine{FreeDiskGB: 70}).FreeGBForImages() != 70 {
		t.Error("FreeGBForImages")
	}

	old := model.Machine{Name: "laptop", OS: "windows", Arch: "amd64", WindowsVMHost: &model.HostCheck{}}
	if !migrateWindowsVMs(&old) || old.WindowsVMsOn() || old.LinuxVMOn() {
		t.Fatalf("a Windows machine without the setup: Windows VMs %v, Linux VM %v", old.WindowsVMs, old.LinuxVMOn())
	}
}
