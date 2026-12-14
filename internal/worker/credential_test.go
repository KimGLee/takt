package worker

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"takt.now/takt/internal/link"
)

// The credential replaces the token in the config in place, so the file
// keeps its mode, and a worker that stopped midway finds a whole config.
func TestStoreLinkConfigSurvivesAStop(t *testing.T) {
	path := filepath.Join(t.TempDir(), "worker.json")
	read := func() link.WorkerConfig {
		var cfg link.WorkerConfig
		data, _ := os.ReadFile(path)
		_ = json.Unmarshal(data, &cfg)
		return cfg
	}
	if err := os.WriteFile(path, []byte(`{"url":"https://c:7743","token":"join","pin":"sha256//k=","name":"laptop"}`), 0o640); err != nil {
		t.Fatal(err)
	}
	cfg := read()
	cfg.Token = "credential"
	if err := storeLinkConfig(path, cfg); err != nil {
		t.Fatal(err)
	}
	if got := read(); got.Token != "credential" || got.Name != "laptop" || got.Pin != "sha256//k=" {
		t.Fatalf("stored %+v", got)
	}
	if st, _ := os.Stat(path); runtime.GOOS != "windows" && st.Mode().Perm() != 0o640 {
		t.Fatalf("the config's mode changed to %v", st.Mode().Perm())
	}
	if _, err := os.Stat(path + ".next"); err == nil {
		t.Fatal("the copy was left behind")
	}

	// Stopped while writing the config: the copy beside it is whole.
	whole, _ := json.Marshal(cfg)
	_ = os.WriteFile(path+".next", whole, 0o600)
	_ = os.WriteFile(path, []byte(`{"url":"https://c:77`), 0o640)
	finishLinkConfig(path)
	if got := read(); got.Token != "credential" {
		t.Fatalf("after a stop midway: %+v", got)
	}

	// Stopped while writing the copy: the config is as it was.
	_ = os.WriteFile(path+".next", []byte(`{"token":"cre`), 0o600)
	finishLinkConfig(path)
	if got := read(); got.Token != "credential" {
		t.Fatalf("a torn copy changed the config: %+v", got)
	}
	if _, err := os.Stat(path + ".next"); err == nil {
		t.Fatal("the torn copy was left behind")
	}
}

// The installer hands the join token over in a file, which is read once
// and removed.
func TestReadTokenFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "token")
	_ = os.WriteFile(path, []byte("tkj_abc\n"), 0o600)
	tok, err := ReadTokenFile(path)
	if err != nil || tok != "tkj_abc" {
		t.Fatal(tok, err)
	}
	if _, err := os.Stat(path); err == nil {
		t.Fatal("the token's file was left behind")
	}
	if _, err := ReadTokenFile(path); err == nil {
		t.Fatal("read a token from no file")
	}
}

// A machine that joins its coordinator again under its name keeps the
// credential it had beside the new token, until a link comes up: it shows
// the coordinator whose name it is, and the worker goes back to it when
// the new token doesn't join.
func TestPreviousCredential(t *testing.T) {
	path := filepath.Join(t.TempDir(), "worker.json")
	write := func(cfg link.WorkerConfig) {
		data, _ := json.Marshal(cfg)
		_ = os.WriteFile(path, data, 0o600)
	}
	fresh := link.WorkerConfig{Token: "new", Pin: "sha256//k=", Name: "laptop"}
	if got := previousCredential(path, fresh); got != "" {
		t.Fatalf("a first join has a previous credential: %q", got)
	}
	write(link.WorkerConfig{Token: "mine", Pin: "sha256//k=", Name: "laptop"})
	if got := previousCredential(path, fresh); got != "mine" {
		t.Fatalf("joining again: %q", got)
	}
	// The last join never linked: what came before it still stands.
	write(link.WorkerConfig{Token: "spent", Previous: "mine", Pin: "sha256//k=", Name: "laptop"})
	if got := previousCredential(path, fresh); got != "mine" {
		t.Fatalf("after a join that never linked: %q", got)
	}
	// Another coordinator, or another name: nothing of the old one is shown.
	write(link.WorkerConfig{Token: "mine", Pin: "sha256//other=", Name: "laptop"})
	if got := previousCredential(path, fresh); got != "" {
		t.Fatalf("another coordinator was shown this machine's credential: %q", got)
	}
	write(link.WorkerConfig{Token: "mine", Pin: "sha256//k=", Name: "desk"})
	if got := previousCredential(path, fresh); got != "" {
		t.Fatalf("under another name: %q", got)
	}
}
