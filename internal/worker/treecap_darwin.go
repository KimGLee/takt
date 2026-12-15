package worker

import (
	"golang.org/x/sys/unix"

	"takt.now/takt/internal/darwinproc"
)

// systemProcs lists the Mac's processes from the kernel (no ps to start
// every half second).
func systemProcs() ([]procEntry, error) {
	kps, err := unix.SysctlKinfoProcSlice("kern.proc.all")
	if err != nil {
		return nil, err
	}
	out := make([]procEntry, 0, len(kps))
	for _, k := range kps {
		out = append(out, procEntry{pid: int(k.Proc.P_pid), ppid: int(k.Eproc.Ppid), pgid: int(k.Eproc.Pgid)})
	}
	return out, nil
}

// systemProcsMemKB is each process's physical footprint, the memory macOS
// charges it (Activity Monitor's Memory: its own pages, compressed ones
// included, not the shared libraries every process maps, which its
// resident size counts again in each). A process the worker may not read
// (a --here job run as its person) falls back to its resident size.
func systemProcsMemKB(pids []int) map[int]int64 {
	out := map[int]int64{}
	var other []int
	for _, p := range pids {
		if kb, ok := darwinproc.FootprintKB(p); ok {
			out[p] = kb
		} else {
			other = append(other, p)
		}
	}
	for p, kb := range psMemKB(other) {
		out[p] = kb
	}
	return out
}
