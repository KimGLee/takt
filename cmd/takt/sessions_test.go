package main

import (
	"os"
	"path/filepath"
	"testing"

	"takt.now/takt/internal/sessions"
)

func TestAgentScratchAtLaunch(t *testing.T) {
	root := t.TempDir()
	for _, key := range []string{"TAKT_JOB_ID", "TAKT_SCRATCH", "TEMP", "TMP", "TMPDIR"} {
		t.Setenv(key, "")
	}
	t.Setenv("TAKT_SCRATCH_DIR", root)
	if ok, err := startScratch("session", "amp", "work"); !ok || err != nil {
		t.Fatal(ok, err)
	}
	for _, key := range []string{"TAKT_SCRATCH", "TEMP", "TMP", "TMPDIR"} {
		if os.Getenv(key) != filepath.Join(root, "session") {
			t.Fatal(key)
		}
	}
	rows, err := sessions.List(root)
	if err != nil || len(rows) != 1 || !rows[0].Active || rows[0].Agent != "amp" || rows[0].Account != "work" {
		t.Fatalf("%+v %v", rows, err)
	}
	t.Setenv("TAKT_SCRATCH", "off")
	if ok, err := startScratch("ignored", "amp", ""); ok || err != nil {
		t.Fatal(ok, err)
	}
}
