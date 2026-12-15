package protect

import (
	"fmt"
	"os"
	"os/exec"
	"unsafe"

	"golang.org/x/sys/windows"

	"takt.now/takt/internal/winjob"
)

const jobObjectQuery = 0x0004

var (
	kernel32       = windows.NewLazySystemDLL("kernel32.dll")
	memoryStatus   = kernel32.NewProc("GlobalMemoryStatusEx")
	openJob        = kernel32.NewProc("OpenJobObjectW")
	isProcessInJob = kernel32.NewProc("IsProcessInJob")
)

func memoryMB() int {
	// MEMORYSTATUSEX
	var m struct {
		Size, Load uint32
		TotalPhys  uint64
		Other      [6]uint64
	}
	m.Size = uint32(unsafe.Sizeof(m))
	if ok, _, _ := memoryStatus.Call(uintptr(unsafe.Pointer(&m))); ok == 0 {
		return 0
	}
	return int(m.TotalPhys >> 20)
}

func processes() (map[int]process, error) {
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil, err
	}
	defer windows.CloseHandle(snap)
	var p windows.ProcessEntry32
	p.Size = uint32(unsafe.Sizeof(p))
	ps := make(map[int]process)
	for err = windows.Process32First(snap, &p); err == nil; err = windows.Process32Next(snap, &p) {
		ps[int(p.ProcessID)] = process{parent: int(p.ParentProcessID), name: windows.UTF16ToString(p.ExeFile[:])}
	}
	if err != windows.ERROR_NO_MORE_FILES {
		return nil, err
	}
	return ps, nil
}

func jobName(pid int, h windows.Handle) (*uint16, error) {
	var created, exit, kernel, user windows.Filetime
	if err := windows.GetProcessTimes(h, &created, &exit, &kernel, &user); err != nil {
		return nil, err
	}
	return windows.UTF16PtrFromString(fmt.Sprintf(`Local\takt-agent-%d-%d`, pid, created.Nanoseconds()))
}

// Only a matching Takt job with the process inside and a working cap
// counts. Terminal hosts can themselves run in a different Job Object.
func SessionProtected(pid int) bool {
	job := sessionJob(pid)
	if job == 0 {
		return false
	}
	windows.CloseHandle(job)
	return true
}

func SessionMemory(pid int) uint64 {
	job := sessionJob(pid)
	if job == 0 {
		return 0
	}
	defer windows.CloseHandle(job)
	// Start small. A growing list of member processes supplies its new size.
	bytes, _ := winjob.PrivateWorkingSet(job, 8)
	return bytes
}

// The caller owns the returned handle.
func sessionJob(pid int) windows.Handle {
	if pid <= 1 {
		return 0
	}
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		return 0
	}
	defer windows.CloseHandle(h)
	name, err := jobName(pid, h)
	if err != nil {
		return 0
	}
	raw, _, _ := openJob.Call(jobObjectQuery, 0, uintptr(unsafe.Pointer(name)))
	if raw == 0 {
		return 0
	}
	job := windows.Handle(raw)

	var member int32
	ok, _, _ := isProcessInJob.Call(uintptr(h), raw, uintptr(unsafe.Pointer(&member)))
	if ok == 0 || member == 0 {
		windows.CloseHandle(job)
		return 0
	}
	var info windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	err = windows.QueryInformationJobObject(job, windows.JobObjectExtendedLimitInformation, uintptr(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info)), nil)
	if err != nil || info.BasicLimitInformation.LimitFlags&windows.JOB_OBJECT_LIMIT_JOB_MEMORY == 0 || info.JobMemoryLimit == 0 {
		windows.CloseHandle(job)
		return 0
	}
	return job
}

// Attach the launcher before it starts the agent. Children inherit membership
// at creation, with no window in which an agent can start uncapped processes.
// The kernel retains the object until its final process exits. Deliberately
// omit KILL_ON_JOB_CLOSE so a hook exiting cannot kill the session.
func applyLimit(pid int, limit uint64) error {
	if uint64(uintptr(limit)) != limit {
		return fmt.Errorf("memory limit too large for this platform")
	}
	const access = windows.PROCESS_QUERY_LIMITED_INFORMATION | windows.PROCESS_SET_QUOTA | windows.PROCESS_TERMINATE | windows.PROCESS_DUP_HANDLE
	h, err := windows.OpenProcess(access, false, uint32(pid))
	if err != nil {
		return err
	}
	defer windows.CloseHandle(h)
	name, err := jobName(pid, h)
	if err != nil {
		return err
	}
	job, err := windows.CreateJobObject(nil, name)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(job)
	var info windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	info.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_JOB_MEMORY
	info.JobMemoryLimit = uintptr(limit)
	if _, err := windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation, uintptr(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info))); err != nil {
		return fmt.Errorf("set agent job limit: %w", err)
	}
	if err := windows.AssignProcessToJobObject(job, h); err != nil {
		return fmt.Errorf("assign agent to capped job: %w", err)
	}
	// Membership keeps limits active, but the object loses its name when
	// its last handle closes. Pin the name for sessions and subsequent
	// hooks with one non-inheritable, query-only handle in the capped
	// process. Windows closes that process's copy when it exits.
	var pin windows.Handle
	if err := windows.DuplicateHandle(windows.CurrentProcess(), job, h, &pin, jobObjectQuery, false, 0); err != nil {
		return fmt.Errorf("retain agent job for session queries: %w", err)
	}
	return nil
}

func launch(bin string, args []string) error {
	cmd := exec.Command(bin, args[1:]...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	return cmd.Run()
}
