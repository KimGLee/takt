package scratch

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSweepWorktreesKeepsEveryCheckoutWithUnmergedOrLocalWork(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	git(t, root, "init", "-q", "--initial-branch=main")
	git(t, root, "commit", "-q", "--allow-empty", "-m", "base")
	now := time.Now()
	old := now.Add(-KeepFor - time.Hour)
	makeTree := func(name string) string {
		t.Helper()
		path := filepath.Join(root, ".claude", "worktrees", name)
		git(t, root, "worktree", "add", "-q", "-b", "worktree-"+name, path)
		return path
	}
	age := func(tree string) {
		t.Helper()
		gitDir, err := worktreeGit(tree, "rev-parse", "--absolute-git-dir")
		if err != nil {
			t.Fatal(err)
		}
		for _, path := range []string{filepath.Join(tree, ".git"), filepath.Join(strings.TrimSpace(gitDir), "index")} {
			if err := os.Chtimes(path, old, old); err != nil {
				t.Fatal(err)
			}
		}
	}
	merged := makeTree("agent-merged")
	dirty := makeTree("agent-dirty")
	unmerged := makeTree("agent-unmerged")
	locked := makeTree("agent-locked")
	recent := makeTree("agent-recent")
	git(t, unmerged, "commit", "-q", "--allow-empty", "-m", "unmerged")
	git(t, root, "worktree", "lock", locked)
	if err := os.WriteFile(filepath.Join(dirty, "notes"), []byte("keep me"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, tree := range []string{merged, dirty, unmerged, locked} {
		age(tree)
	}
	t.Run("keep the current checkout through a symlink", func(t *testing.T) {
		alias := filepath.Join(t.TempDir(), "alias")
		if err := os.Symlink(merged, alias); err != nil {
			t.Skipf("symlinks unavailable: %v", err)
		}
		result, err := SweepWorktrees(alias, now, true)
		if err != nil {
			t.Fatal(err)
		}
		for _, entry := range result {
			if entry.Dir == merged {
				t.Fatalf("included the active checkout: %+v", entry)
			}
		}
	})
	for _, dry := range []bool{true, false} {
		result, err := SweepWorktrees(root, now, dry)
		if err != nil {
			t.Fatal(err)
		}
		got := map[string]bool{}
		for _, entry := range result {
			got[entry.Dir] = entry.Removed
		}
		if len(got) != 3 || !got[merged] || got[dirty] || got[unmerged] {
			t.Fatalf("dry run %t: %+v", dry, result)
		}
		if _, err := os.Stat(merged); (err == nil) != dry {
			t.Fatalf("merged checkout, dry run %t: %v", dry, err)
		}
		for _, tree := range []string{dirty, unmerged, locked, recent} {
			if _, err := os.Stat(tree); err != nil {
				t.Fatal(err)
			}
		}
	}
	git(t, root, "show-ref", "--verify", "refs/heads/worktree-agent-merged")
}
