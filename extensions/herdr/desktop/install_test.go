package desktop

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLocalDesktopLifecycle(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HERDR_APP_HOME", "")
	base := appHome(home)
	ensure := func() {
		t.Helper()
		if err := Ensure(home); err != nil {
			t.Fatal(err)
		}
	}
	ensure()
	if _, err := os.Stat(base); !os.IsNotExist(err) {
		t.Fatal("created a Herdr profile")
	}
	if err := os.MkdirAll(base, 0700); err != nil {
		t.Fatal(err)
	}
	ensure()
	path := filepath.Join(base, "mods", "takt", "main.js")
	first, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	ensure()
	if next, err := os.Stat(path); err != nil || !os.SameFile(first, next) {
		t.Fatal("rewrote unchanged mod")
	}
	if _, err := Configure(home, false); err != nil {
		t.Fatal(err)
	}
	ensure()
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("ignored explicit uninstall")
	}
	if _, err := Configure(home, true); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(base, "layouts")); !os.IsNotExist(err) {
		t.Fatal("changed layouts")
	}
}
