package protect

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

func TestWindowsAgentJob(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	const arg = "-test.run=^TestWindowsAgentJob$"
	switch os.Getenv("TAKT_GUARD_TEST") {
	case "launch":
		name, err := jobName(os.Getpid(), windows.CurrentProcess())
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(os.Getenv("TAKT_GUARD_JOB"), []byte(windows.UTF16PtrToString(name)), 0600); err != nil {
			t.Fatal(err)
		}
		os.Setenv("TAKT_GUARD_TEST", "agent")
		if err := RunAgent("sample", "", "512M", []string{exe, arg}); err != nil {
			t.Fatal(err)
		}
		if !SessionProtected(os.Getpid()) {
			t.Fatal("launcher not in a capped Takt job")
		}
	case "agent":
		var info windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
		if err := windows.QueryInformationJobObject(0, windows.JobObjectExtendedLimitInformation, uintptr(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info)), nil); err != nil {
			t.Fatal(err)
		}
		if info.JobMemoryLimit != 512<<20 || info.BasicLimitInformation.LimitFlags&windows.JOB_OBJECT_LIMIT_JOB_MEMORY == 0 {
			t.Errorf("cap not inherited: %+v", info)
		}
		// Even a child must get a failed allocation over the aggregate limit.
		addr, err := windows.VirtualAlloc(0, 600<<20, windows.MEM_COMMIT|windows.MEM_RESERVE, windows.PAGE_READWRITE)
		if err == nil {
			_ = windows.VirtualFree(addr, 0, windows.MEM_RELEASE)
			t.Fatal("job allowed an allocation above its cap")
		}
		r, err := ProtectSelf(os.Getppid())
		if err != nil || !r.AlreadyProtected {
			t.Fatalf("attach again: %+v %v", r, err)
		}
	default:
		marker := filepath.Join(t.TempDir(), "job")
		c := exec.Command(exe, arg)
		c.Env = append(os.Environ(), "TAKT_GUARD_TEST=launch", "TAKT_GUARD_JOB="+marker)
		if out, err := c.CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
		data, err := os.ReadFile(marker)
		if err != nil {
			t.Fatal(err)
		}
		name, err := windows.UTF16PtrFromString(string(data))
		if err != nil {
			t.Fatal(err)
		}
		if raw, _, err := openJob.Call(jobObjectQuery, 0, uintptr(unsafe.Pointer(name))); raw != 0 {
			windows.CloseHandle(windows.Handle(raw))
			t.Fatal("job handle survived the launcher and its children")
		} else if err != windows.ERROR_FILE_NOT_FOUND {
			t.Fatalf("querying the finished job: %v", err)
		}
	}
}
