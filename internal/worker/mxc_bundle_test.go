package worker

import (
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func TestMXCBundle(t *testing.T) {
	root := t.TempDir()
	adapter, check := []byte("adapter"), []byte("probe")
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			if _, err := unpackMXC(root, adapter, check); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	path, err := unpackMXC(root, adapter, check)
	if err != nil {
		t.Fatal(err)
	}
	next, err := unpackMXC(root, adapter, []byte("other"))
	if err != nil || next == path {
		t.Fatalf("upgrade %s: %v", next, err)
	}
	for _, file := range []string{path, filepath.Join(filepath.Dir(path), "takt_mxc_check.exe")} {
		if err := os.WriteFile(file, []byte("changed"), 0700); err != nil {
			t.Fatal(err)
		}
		if _, err := unpackMXC(root, adapter, check); err == nil {
			t.Fatal("accepted altered helper", file)
		}
		if err := os.WriteFile(path, adapter, 0700); err != nil {
			t.Fatal(err)
		}
	}
}

func TestMXCWorkerOverride(t *testing.T) {
	for _, value := range []string{"off", "./takt-mxc", "takt-mxc"} {
		t.Setenv("TAKT_MXC", value)
		if _, err := adapterPath(); err == nil {
			t.Fatal("accepted", value)
		}
	}
	path := filepath.Join(t.TempDir(), "trusted")
	t.Setenv("TAKT_MXC", path)
	if got, err := adapterPath(); err != nil || got != path {
		t.Fatal(got, err)
	}
}
