package protect

func below(ps map[int]process, pid, root int) bool {
	for depth := 0; pid > 1 && depth < 128; depth++ {
		if pid == root {
			return true
		}
		pid = ps[pid].parent
	}
	return false
}

// A misbehaving child should not take the agent down with it. Stop only
// the biggest child per sample. Stop the root only if it alone is too big.
func overLimit(ps map[int]process, root, guard int, limit uint64, footprint func(int) (int64, bool)) int {
	var total, biggest uint64
	victim := 0
	for pid := range ps {
		if pid == guard || !below(ps, pid, root) {
			continue
		}
		kb, ok := footprint(pid)
		if !ok || kb <= 0 {
			continue
		}
		size := uint64(kb) << 10
		total += size
		if pid == root {
			if size > limit {
				return root
			}
		} else if size > biggest {
			biggest = size
			victim = pid
		}
	}
	if total > limit {
		return victim
	}
	return 0
}
