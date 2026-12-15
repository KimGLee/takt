package worker

func nativeJobsUsage() (map[string]int, map[string]float64, bool) {
	attempts, ok := nativeAttempts(func(req ExecRequest) bool {
		// Native jobs include shipped snapshots and in-place commands.
		return req.Container == nil && (req.NativeMac || req.SnapshotRef == "" || req.RepoID == "")
	})
	if !ok || len(attempts) == 0 {
		return nil, nil, ok
	}
	procs := listProcs()
	if procs == nil {
		return nil, nil, false
	}
	memory, cpu := make(map[string]int), make(map[string]float64)
	for dir, req := range attempts {
		if root := liveRunnerPID(dir, procs); root > 0 {
			mem, cores := nativeTreeUsage(procs, root)
			if mem > 0 {
				memory[req.JobID] += mem
				cpu[req.JobID] += cores
			}
		}
	}
	return memory, cpu, true
}

// Read the job's process tree from one host snapshot. The runner is only a
// supervisor. Takt counts the native command and its descendants.
func nativeTreeUsage(procs map[int]procInfo, runner int) (mb int, cores float64) {
	var rssKB int64
	for _, p := range descendants(procs, runner) {
		rssKB += p.rssKB
		cores += p.cpuPct / 100
	}
	return int((rssKB + 1023) / 1024), cores
}
