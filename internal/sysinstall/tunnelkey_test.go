package sysinstall

import (
	"os"
	"path/filepath"
	"testing"

	"takt.now/takt/internal/paths"
)

// takt uninstall on a whole-machine install takes the tunnel key out of a
// home's authorized_keys, and says whether it was there.
func TestRemoveTunnelKeySaysWhetherItWasThere(t *testing.T) {
	home := t.TempDir()
	p := filepath.Join(home, ".ssh", "authorized_keys")
	_ = os.MkdirAll(filepath.Dir(p), 0o700)
	if RemoveTunnelKey(home) {
		t.Fatal("removed a key from no file")
	}
	_ = os.WriteFile(p, []byte("ssh-ed25519 AAAAmine me@laptop\n"), 0o600)
	if RemoveTunnelKey(home) {
		t.Fatal("removed a key that isn't Takt's")
	}
	_ = os.WriteFile(p, []byte("ssh-ed25519 AAAAmine me@laptop\ncommand=\"/bin/false\" ssh-ed25519 AAAAtakt takt-tunnel\n"), 0o600)
	if !RemoveTunnelKey(home) {
		t.Fatal("the tunnel key stayed")
	}
	if b, _ := os.ReadFile(p); string(b) != "ssh-ed25519 AAAAmine me@laptop\n" {
		t.Fatalf("authorized_keys:\n%s", b)
	}
}

// A whole-machine worker removed from its fleet leaves a marker, and the
// root step before its service's next start takes the tunnel key out of
// root's and its people's authorized_keys, once. Without the marker it
// touches nothing: a machine joining through a tunnel keeps its key.
func TestRootStepFinishesLeavingTheFleet(t *testing.T) {
	homes := t.TempDir()
	old := homeOf
	defer func() { homeOf = old }()
	homeOf = func(name string) string {
		if name == "nobody-here" {
			return ""
		}
		return filepath.Join(homes, name)
	}
	keys := func(name string) string { return filepath.Join(homes, name, ".ssh", "authorized_keys") }
	line := "command=\"/bin/false\" ssh-ed25519 AAAAtakt takt-tunnel\n"
	put := func() {
		for _, n := range []string{"root", "ann"} {
			_ = os.MkdirAll(filepath.Dir(keys(n)), 0o700)
			_ = os.WriteFile(keys(n), []byte("ssh-ed25519 AAAAmine me\n"+line), 0o600)
		}
	}
	sys := paths.System{State: t.TempDir(), Users: []string{"ann", "nobody-here"}}
	var said []string
	put()
	finishLeaving(sys, func(s string) { said = append(said, s) })
	for _, n := range []string{"root", "ann"} {
		if b, _ := os.ReadFile(keys(n)); string(b) != "ssh-ed25519 AAAAmine me\n"+line {
			t.Fatalf("%s's key went without the machine leaving:\n%s", n, b)
		}
	}
	_ = os.WriteFile(LeftFleetMarker(sys), nil, 0o600)
	finishLeaving(sys, func(s string) { said = append(said, s) })
	for _, n := range []string{"root", "ann"} {
		if b, _ := os.ReadFile(keys(n)); string(b) != "ssh-ed25519 AAAAmine me\n" {
			t.Fatalf("%s's authorized_keys after leaving:\n%s", n, b)
		}
	}
	if len(said) != 2 {
		t.Fatalf("said %v", said)
	}
	if _, err := os.Stat(LeftFleetMarker(sys)); err == nil {
		t.Fatal("the marker stayed")
	}
}
