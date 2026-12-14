//go:build !darwin && !windows

package worker

func nativeJobsUsage() (map[string]int, map[string]float64, bool) {
	return nil, nil, false
}
