//go:build !windows

package worker

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
)

// A whole-machine install's worker, removed from its fleet, takes the
// coordinator's tunnel key out of its people's authorized_keys, as each of
// them: the line, and only it, with the file's mode kept. Before, only a
// per-user worker removed it, and a whole-machine one left the key behind.
func TestRemovedSystemWorkerTakesTheTunnelKeyOut(t *testing.T) {
	homes := t.TempDir()
	old := runAsPerson
	defer func() { runAsPerson = old }()
	runAsPerson = func(ctx context.Context, name, script string) (string, error) {
		c := exec.CommandContext(ctx, "sh", "-c", script)
		c.Env = append(os.Environ(), "HOME="+filepath.Join(homes, name))
		out, err := c.Output()
		return string(out), err
	}
	keys := func(name string) string { return filepath.Join(homes, name, ".ssh", "authorized_keys") }
	write := func(name, body string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(keys(name)), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(keys(name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	tunnel := "restrict,port-forwarding,permitlisten=\"127.0.0.1:7743\",permitopen=\"127.0.0.1:1\",command=\"/bin/false\" ssh-ed25519 AAAAtakt takt-tunnel\n"
	write("ann", "ssh-ed25519 AAAAmine ann@laptop\n"+tunnel+"ssh-rsa AAAAother other\n")
	write("bob", "ssh-ed25519 AAAAbob bob@desk takt-tunnel-not\n")
	write("eve", tunnel)
	_ = os.MkdirAll(filepath.Join(homes, "dan"), 0o700) // no authorized_keys at all

	got := removeTunnelKeysOf([]string{"ann", "bob", "dan", "eve"})
	if !slices.Equal(got, []string{"ann", "eve"}) {
		t.Fatalf("removed for %v", got)
	}
	if b, _ := os.ReadFile(keys("ann")); string(b) != "ssh-ed25519 AAAAmine ann@laptop\nssh-rsa AAAAother other\n" {
		t.Fatalf("ann's authorized_keys:\n%s", b)
	}
	if b, _ := os.ReadFile(keys("bob")); string(b) != "ssh-ed25519 AAAAbob bob@desk takt-tunnel-not\n" {
		t.Fatalf("bob's authorized_keys changed:\n%s", b)
	}
	if b, err := os.ReadFile(keys("eve")); err != nil || string(b) != "" {
		t.Fatalf("eve's authorized_keys: %q %v", b, err)
	}
	if st, _ := os.Stat(keys("ann")); st.Mode().Perm() != 0o600 {
		t.Fatalf("ann's authorized_keys is now %v", st.Mode().Perm())
	}
	left, _ := filepath.Glob(filepath.Join(homes, "*", ".ssh", "authorized_keys.*"))
	if len(left) != 0 {
		t.Fatalf("left behind: %v", left)
	}
}
