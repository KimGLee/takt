package worker

import (
	"errors"
	"math"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	kernelJobUsage = windows.NewLazySystemDLL("kernel32.dll")
	openUsageJob   = kernelJobUsage.NewProc("OpenJobObjectW")
	processMemory  = kernelJobUsage.NewProc("K32GetProcessMemoryInfo")

	windowsNativeCPU struct {
		sync.Mutex
		at  time.Time
		cpu map[string]int64
	}
)

// Native jobs run in named Job Objects that the serving worker can query
// without asking the detached runner to retain or send any state.
func nativeJobsUsage() (map[string]int, map[string]float64, bool) {
	attempts, ok := nativeAttempts(func(req ExecRequest) bool { return req.Container == nil })
	if !ok || len(attempts) == 0 {
		return nil, nil, ok
	}
	windowsNativeCPU.Lock()
	defer windowsNativeCPU.Unlock()
	now := time.Now()
	seconds := now.Sub(windowsNativeCPU.at).Seconds()
	measured := !windowsNativeCPU.at.IsZero() && seconds >= 1
	memory, cpu := make(map[string]int), make(map[string]float64)
	counts := make(map[string]int64)
	for _, req := range attempts {
		name := jobObjectName(req.JobID, req.Attempt)
		for _, object := range []string{name, name + "-prepare"} {
			mb, ticks := readNativeJobObject(object)
			if mb > 0 {
				memory[req.JobID] += mb
			}
			if ticks >= 0 {
				counts[object] = ticks
				if previous, ok := windowsNativeCPU.cpu[object]; ok && measured && ticks >= previous {
					cpu[req.JobID] += math.Round(float64(ticks-previous)/1e7/seconds*10) / 10
				}
			}
		}
	}
	if windowsNativeCPU.at.IsZero() || measured {
		windowsNativeCPU.at, windowsNativeCPU.cpu = now, counts
	}
	return memory, cpu, true
}

// JOB_OBJECT_QUERY opens only existing Job Objects, with query access.
func readNativeJobObject(name string) (int, int64) {
	const jobObjectQuery = 0x0004
	p, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return 0, -1
	}
	handle, _, _ := openUsageJob.Call(jobObjectQuery, 0, uintptr(unsafe.Pointer(p)))
	if handle == 0 {
		return 0, -1
	}
	job := windows.Handle(handle)
	defer windows.CloseHandle(job)
	var accounting struct {
		totalUser, totalKernel, periodUser, periodKernel int64
		pageFaults, processes, active, terminated        uint32
	}
	if err := windows.QueryInformationJobObject(job, windows.JobObjectBasicAccountingInformation, uintptr(unsafe.Pointer(&accounting)), uint32(unsafe.Sizeof(accounting)), nil); err != nil {
		return 0, -1
	}
	if accounting.active == 0 {
		return 0, -1
	}
	mem, err := jobPrivateWorkingSet(job, accounting.active)
	if err != nil {
		// An older Windows release or an inaccessible process keeps its
		// reservation. CPU accounting is still available for the job.
		mem = 0
	}
	return int((mem + (1<<20 - 1)) >> 20), accounting.totalUser + accounting.totalKernel
}

func jobPrivateWorkingSet(job windows.Handle, count uint32) (uint64, error) {
	headerWords := int(8 / unsafe.Sizeof(uintptr(0)))
	// The first two DWORDs hold assigned and listed process counts.
	for {
		data := make([]uintptr, int(count)+headerWords)
		header := (*[2]uint32)(unsafe.Pointer(&data[0]))
		err := windows.QueryInformationJobObject(job, windows.JobObjectBasicProcessIdList, uintptr(unsafe.Pointer(&data[0])), uint32(len(data))*uint32(unsafe.Sizeof(data[0])), nil)
		if errors.Is(err, windows.ERROR_MORE_DATA) && header[0] > count {
			count = header[0]
			continue
		}
		if err != nil {
			return 0, err
		}
		if header[1] > count {
			return 0, windows.ERROR_MORE_DATA
		}
		var bytes uint64
		for _, pid := range data[headerWords : headerWords+int(header[1])] {
			workingSet, err := privateWorkingSet(uint32(pid))
			if err != nil {
				return 0, err
			}
			bytes += uint64(workingSet)
		}
		return bytes, nil
	}
}

func privateWorkingSet(pid uint32) (uintptr, error) {
	proc, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return 0, err
	}
	defer windows.CloseHandle(proc)
	// PROCESS_MEMORY_COUNTERS_EX2 gives private resident bytes, so pages
	// shared between processes aren't counted many times.
	var counters struct {
		size, pageFaults                               uint32
		peakWorkingSet, workingSet, peakPaged, paged   uintptr
		peakNonpaged, nonpaged, pagefile, peakPagefile uintptr
		privateCommit, privateWorkingSet               uintptr
		sharedCommit                                   uint64
	}
	counters.size = uint32(unsafe.Sizeof(counters))
	success, _, err := processMemory.Call(uintptr(proc), uintptr(unsafe.Pointer(&counters)), uintptr(counters.size))
	if success == 0 {
		return 0, err
	}
	return counters.privateWorkingSet, nil
}
