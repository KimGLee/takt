package protect

import "testing"

func TestDefaultMemorySizing(t *testing.T) {
	if got := DefaultMemoryLow(65536); got != "16G" {
		t.Fatalf("64G host: expected 16G, got %q", got)
	}
	if got := DefaultMemoryLow(61440); got != "15G" {
		t.Fatalf("60G host: expected 15G, got %q", got)
	}
	if got := DefaultMemoryLow(32768); got != "8G" {
		t.Fatalf("32G host: expected 8G, got %q", got)
	}
	if got := DefaultMemoryLow(16384); got != "4G" {
		t.Fatalf("16G host: expected 4G, got %q", got)
	}
	if got := DefaultMemoryMax(61440); got != "54G" {
		t.Fatalf("60G host max: expected 54G, got %q", got)
	}
}

func TestIsKnownAgent(t *testing.T) {
	for _, name := range []string{"claude", "codex", "agy", "cursor-agent", "gemini", "agent", "pi", "amp", "grok", "copilot", "opencode", "antigravity"} {
		if !isKnownAgent(name) {
			t.Fatalf("expected %q to be recognized as an agent", name)
		}
	}
	if isKnownAgent("bash") {
		t.Fatalf("bash should not be recognized as an agent")
	}
}

func TestDefaultSessionCaps(t *testing.T) {
	for _, c := range []struct{ total, high, max int }{
		{63488, 12697, 15872}, // 62 GB: a fifth and a quarter
		{16384, 4096, 6144},   // 16 GB: the 4 GB floor, 2 GB above it
		{8192, 4096, 6144},
		{0, 0, 0}, // unknown: no caps
	} {
		if h, m := DefaultSessionCaps(c.total); h != c.high || m != c.max {
			t.Errorf("DefaultSessionCaps(%d) = %d, %d, want %d, %d", c.total, h, m, c.high, c.max)
		}
	}
}

func TestSessionBytes(t *testing.T) {
	for s, want := range map[string]uint64{"": 6 << 30, "1024": 1024, "512M": 512 << 20, "4g": 4 << 30, "1T": 1 << 40, "3K": 3072} {
		if got, err := sessionBytes(16384, s); err != nil || got != want {
			t.Errorf("%q: got %d,%v want %d", s, got, err, want)
		}
	}
	for _, s := range []string{"", "0", "-1", "18446744073709551615G", "M", "1xyz"} {
		if _, err := sessionBytes(0, s); err == nil {
			t.Errorf("accepted %q", s)
		}
	}
}
