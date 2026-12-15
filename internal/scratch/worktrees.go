package scratch

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"takt.now/takt/internal/gitship"
)

// SweepWorktrees removes old, clean Claude Code agent worktrees in this
// repository when their checked-out commits are reachable from its default
// branch. Git removes only the checkout registration and its folder, leaving
// the agent's branch in place.
func SweepWorktrees(dir string, now time.Time, dry bool) ([]Swept, error) {
	// Git lists physical paths. Resolve the caller's directory too, so a
	// symlink (including /var on macOS) cannot hide the active checkout.
	dir, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	dir, err = filepath.EvalSymlinks(dir)
	if err != nil {
		return nil, err
	}
	out, err := worktreeGit(dir, "worktree", "list", "--porcelain", "-z")
	if err != nil {
		return nil, err
	}
	records := strings.Split(out, "\x00\x00")
	repo := filepath.FromSlash(strings.TrimPrefix(strings.SplitN(records[0], "\x00", 2)[0], "worktree "))
	parent := filepath.Join(repo, ".claude", "worktrees")
	branch, remote := gitship.DefaultBranch(repo)
	bases := []string{remote}
	if branch == "" {
		for _, name := range []string{"main", "master"} {
			ref := "refs/heads/" + name
			if _, err := worktreeGit(repo, "show-ref", "--verify", "--quiet", ref); err == nil {
				bases = append(bases, ref)
				break
			}
		}
	} else {
		bases = append(bases, "refs/heads/"+branch)
	}

	var swept []Swept
	for _, record := range records[1:] {
		fields := strings.Split(record, "\x00")
		if len(fields) < 2 || !strings.HasPrefix(fields[0], "worktree ") {
			continue
		}
		tree := filepath.Clean(filepath.FromSlash(strings.TrimPrefix(fields[0], "worktree ")))
		if filepath.Dir(tree) != parent || !strings.HasPrefix(filepath.Base(tree), "agent-") || within(dir, tree) {
			continue
		}
		locked, agentBranch := false, false
		for _, field := range fields[1:] {
			if field == "locked" || strings.HasPrefix(field, "locked ") || field == "prunable" || strings.HasPrefix(field, "prunable ") {
				locked = true
				break
			}
			agentBranch = agentBranch || field == "branch refs/heads/worktree-"+filepath.Base(tree)
		}
		if locked || !agentBranch || !worktreeOld(tree, now) {
			continue
		}

		merged := false
		// Query the checkout's current HEAD, not the earlier worktree listing.
		for _, base := range bases {
			if base != "" {
				if _, err := worktreeGit(tree, "merge-base", "--is-ancestor", "HEAD", base); err == nil {
					merged = true
					break
				}
			}
		}
		if !merged {
			swept = append(swept, Swept{Dir: tree, Kept: "its commit is not on the default branch"})
			continue
		}
		status, err := worktreeGit(tree, "status", "--porcelain", "--untracked-files=all", "--ignored=matching")
		if err != nil || status != "" {
			swept = append(swept, Swept{Dir: tree, Kept: "its checkout is not clean"})
			continue
		}
		if !dry {
			if _, err := worktreeGit(repo, "worktree", "remove", "--", tree); err != nil {
				swept = append(swept, Swept{Dir: tree, Kept: err.Error()})
				continue
			}
		}
		swept = append(swept, Swept{Dir: tree, Removed: true})
	}
	return swept, nil
}

func within(dir, parent string) bool {
	rel, err := filepath.Rel(parent, dir)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func worktreeOld(tree string, now time.Time) bool {
	gitDir, err := worktreeGit(tree, "rev-parse", "--absolute-git-dir")
	if err != nil {
		return false
	}
	for _, path := range []string{filepath.Join(tree, ".git"), filepath.Join(strings.TrimSpace(gitDir), "index")} {
		st, err := os.Stat(path)
		if err != nil || now.Sub(st.ModTime()) < KeepFor {
			return false
		}
	}
	return true
}

func worktreeGit(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	for _, variable := range os.Environ() {
		name, _, _ := strings.Cut(variable, "=")
		switch name {
		case "GIT_DIR", "GIT_WORK_TREE", "GIT_COMMON_DIR", "GIT_INDEX_FILE", "GIT_OPTIONAL_LOCKS":
		default:
			cmd.Env = append(cmd.Env, variable)
		}
	}
	cmd.Env = append(cmd.Env, "GIT_OPTIONAL_LOCKS=0")
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("git %s: %w", args[0], err)
	}
	return string(out), nil
}
