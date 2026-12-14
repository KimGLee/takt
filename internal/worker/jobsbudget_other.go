//go:build !linux

package worker

import "takt.now/takt/internal/model"

// Only Linux has cgroups to measure the jobs in and a ceiling to put on them.
func cgroupV2(string) bool { return false }

func applyJobsBudget(model.Machine, int, int) int { return 0 }
