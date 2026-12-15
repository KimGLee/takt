package darwinproc

import (
	"syscall"
	"unsafe"

	"golang.org/x/sys/unix"
)

// rusageInfoV0 is the start of struct rusage_info_v0 (sys/resource.h).
type rusageInfoV0 struct {
	UUID          [16]byte
	UserTime      uint64
	SystemTime    uint64
	PkgIdleWkups  uint64
	InterruptWkup uint64
	Pageins       uint64
	WiredSize     uint64
	ResidentSize  uint64
	PhysFootprint uint64
	ProcStartAbs  uint64
	ProcExitAbs   uint64
}

// FootprintKB is proc_pid_rusage(pid, RUSAGE_INFO_V0)'s
// ri_phys_footprint, through the proc_info system call libproc wraps
// (Takt builds without cgo).
func FootprintKB(pid int) (int64, bool) {
	const procInfoCallPIDRusage, rusageInfoV0Flavor = 9, 0
	var ri rusageInfoV0
	_, _, errno := syscall.Syscall6(unix.SYS_PROC_INFO, procInfoCallPIDRusage, uintptr(pid), rusageInfoV0Flavor, 0, uintptr(unsafe.Pointer(&ri)), 0)
	if errno != 0 {
		return 0, false
	}
	return int64(ri.PhysFootprint >> 10), true
}
