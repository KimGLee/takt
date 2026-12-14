//go:build !linux

package worker

import "takt.now/takt/internal/model"

// Only Linux has cgroups to measure the jobs in and a ceiling to put on them.
func cgroupV2(string) bool { return false }

func applyJobsBudget(model.Machine, int, int) int { return 0 }

// jobMemLimitMB is the memory limit a job of memMB runs under: its size,
// where no shared budget holds the jobs.
func jobMemLimitMB(memMB int, _ bool) int { return memMB }
