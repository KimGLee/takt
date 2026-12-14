package install

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestHerdrCoreTemplatesStartTaktAgentsAndPreserveLocalEdits(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "herdr-core", "templates")
	files, existing, err := HerdrTemplates(dir)
	if err != nil || len(files) != 2 || len(existing) != 0 {
		t.Fatalf("templates: %v, existing: %v, error: %v", files, existing, err)
	}
	for name, command := range map[string]string{
		"takt-claude": "takt agent --name claude -- claude",
		"takt-codex":  "takt agent --name codex -- codex --no-daemon",
	} {
		data, err := os.ReadFile(filepath.Join(dir, name+".md"))
		if err != nil || !strings.Contains(string(data), "\nname: "+name+"\n") || !strings.Contains(string(data), "\ncommand: "+command+"\n") {
			t.Fatalf("bad template %s: %s (%v)", name, data, err)
		}
	}
	saved := filepath.Join(dir, "takt-codex.md")
	if err := os.WriteFile(saved, []byte("my preferences"), 0o600); err != nil {
		t.Fatal(err)
	}
	files, existing, err = HerdrTemplates(dir)
	if err != nil || len(files) != 0 || len(existing) != 2 {
		t.Fatalf("rerun: templates %v, existing %v, error %v", files, existing, err)
	}
	if data, err := os.ReadFile(saved); err != nil || string(data) != "my preferences" {
		t.Fatalf("saved template was overwritten: %s (%v)", data, err)
	}
}
