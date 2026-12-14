package worker

import "testing"

func TestParseInputIdle(t *testing.T) {
	ioreg := `    | |   "HIDIdleTime" = 1805000000000` + "\n"
	if got := parseInputIdle(ioreg, "carmine  console  Dec 14 09:00\n"); got == nil || *got != 1805 {
		t.Fatalf("idle %v, want 1805 seconds", got)
	}
	if got := parseInputIdle(ioreg, "carmine  ttys001  Dec 14 17:00 (192.168.8.20)\n"); got == nil || *got != 0 {
		t.Fatalf("a remote login is someone using it: idle %v, want 0", got)
	}
	if got := parseInputIdle("nothing", ""); got != nil {
		t.Fatalf("no reading: want unknown, got %d", *got)
	}
}
