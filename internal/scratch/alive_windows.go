package scratch

import (
	"errors"
	"time"

	"golang.org/x/sys/windows"
)

// A terminal can sit idle much longer than KeepFor. Keep its folder even
// when the user can no longer query the process (e.g. after elevation).
func processAlive(pid int, _ time.Time) bool {
	h, err := windows.OpenProcess(windows.SYNCHRONIZE, false, uint32(pid))
	if err != nil {
		return !errors.Is(err, windows.ERROR_INVALID_PARAMETER)
	}
	defer windows.CloseHandle(h)
	status, err := windows.WaitForSingleObject(h, 0)
	return err != nil || status != windows.WAIT_OBJECT_0
}
