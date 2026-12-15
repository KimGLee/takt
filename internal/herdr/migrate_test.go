package herdr

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

func TestMigrationPlan(t *testing.T) {
	dir := t.TempDir()
	const id = "01234567-89ab-cdef-0123-456789abcdef"
	p := Pane{ID: "w1:p1", Space: "sp" + strings.Repeat("a", 32), Tab: "tb" + strings.Repeat("b", 32), Dir: dir, Name: "test", Program: "codex", Resume: id}
	plan := Plan{Session: "work", Panes: []Pane{p}}
	path := filepath.Join(dir, "plan.json")
	if err := plan.Save(path); err != nil {
		t.Fatal(err)
	}
	if err := plan.Save(path); err == nil {
		t.Fatal("overwrote a plan")
	}
	if info, err := os.Stat(path); err != nil || runtime.GOOS != "windows" && info.Mode().Perm()&0077 != 0 {
		t.Fatal("plan must be private")
	}
	loaded, err := Load(path)
	if err != nil || !slices.Equal(loaded.Panes, plan.Panes) || loaded.Session != plan.Session {
		t.Fatal("lost migration data", err)
	}
	for _, a := range []string{"codex", "claude"} {
		p.Program = a
		args, err := p.args("takt", "work")
		if err != nil {
			t.Fatal(err)
		}
		for _, s := range []string{"--keep", "herdr.space=" + p.Space, "herdr.tab=" + p.Tab, p.identity("work"), dir} {
			if !slices.Contains(args, s) {
				t.Fatalf("missing %s in %q", s, args)
			}
		}
		resume := "resume"
		if a == "claude" {
			resume = "--resume"
		}
		if !slices.Equal(args[slices.Index(args, "--")+1:], []string{"takt", "agent", "--name", a, "--", a, resume, id}) {
			t.Fatalf("unexpected command %q", args)
		}
	}
	for _, bad := range []string{"", "--continue", "; rm", "last"} {
		p.Resume = bad
		if _, err := p.args("takt", "work"); err == nil {
			t.Fatalf("accepted resume %q", bad)
		}
	}
	p.Program = "other"
	if _, err := p.args("takt", "work"); err == nil {
		t.Fatal("accepted arbitrary executable")
	}
	p.Program = "fish"
	p.Resume = ""
	if p.identity("work") == p.identity("home") {
		t.Fatal("merged distinct shell panes")
	}
}

func TestMigratePreview(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell fixture")
	}
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	script := `#!/bin/sh
echo '{"result":{"snapshot":{"tabs":[{"tab_id":"t1","label":"A test"}],"panes":[
{"pane_id":"p1","workspace_id":"w1","tab_id":"t1","agent":"claude","cwd":"/work","agent_session":{"agent":"claude","kind":"id","value":"01234567-89ab-cdef-0123-456789abcdef"}},
{"pane_id":"p2","workspace_id":"w1","tab_id":"t1","agent":"codex","cwd":"/work"},
{"pane_id":"p3","workspace_id":"w1","tab_id":"t1","agent":"other","cwd":"/work"}
]}}}'
`
	if err := os.WriteFile(filepath.Join(dir, "herdr"), []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	plan, err := Inspect(t.Context(), "work", &out)
	if err != nil || len(plan.Panes) != 2 {
		t.Fatalf("%v %v", plan, err)
	}
	a, b := plan.Panes[0], plan.Panes[1]
	if a.Name != "a-test" || b.Name == a.Name || a.Space != b.Space || a.Tab != b.Tab || a.Resume == "" || b.Resume != "" {
		t.Fatalf("bad plan %v", plan)
	}
	plan.Preview(&out)
	if !strings.Contains(out.String(), "skipped") || !strings.Contains(out.String(), "UUID") {
		t.Fatal(out.String())
	}
}
