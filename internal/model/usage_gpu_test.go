package model

import (
	"strings"
	"testing"
)

// A job's end-of-run line says its peak GPU memory where it was measured.
func TestUsageSummarySaysPeakGPUMemory(t *testing.T) {
	j := Job{PeakMemMB: 3174, ReservedMemMB: 4096, PeakGPUMemMB: 2662, AvgCPUCores: 1.2, ReservedCores: 2}
	if got := j.UsageSummary(); !strings.Contains(got, "used 3.1G of 4G reserved, 2.6G GPU memory, 1.2 of 2 cores") {
		t.Fatalf("summary %q", got)
	}
	j.Needs.GPUMemMB = 8192
	if got := j.UsageSummary(); !strings.Contains(got, "2.6G of 8G GPU memory asked") {
		t.Fatalf("summary %q", got)
	}
	j.PeakGPUMemMB = 0
	if got := j.UsageSummary(); strings.Contains(got, "GPU") {
		t.Fatalf("summary %q names GPU memory nobody measured", got)
	}
}
