//go:build !windows

package worker

import (
	"context"
	"testing"
	"time"
)

func TestParseDarwinMemoryPressurePct(t *testing.T) {
	sample := "The system has 17179869184 (1048576 pages with a page size of 16384).\nSystem-wide memory free percentage: 70%\n"
	if got := parseDarwinMemoryPressurePct(sample); got != 70 {
		t.Fatalf("expected 70, got %d", got)
	}
}

func TestDeveloperToolProbeBoundsChildOutput(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	start := time.Now()
	if _, err := developerToolOutput(ctx, "sh", "-c", "sleep 5 & wait"); err == nil || time.Since(start) > 3*time.Second {
		t.Fatalf("probe took %s, error %v", time.Since(start), err)
	}
}
