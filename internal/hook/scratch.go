package hook

import (
	"os"
	"path/filepath"
	"strings"
	"time"

	"takt.now/takt/internal/scratch"
)

// The session's scratch folder: the session hook makes it and tells the
// agent, and the pre-tool hook turns away a command that would make a new
// folder in the shared temp or cache folders instead, where nothing ever
// removes it.

// scratchLine is what the session hook says about dir.
func scratchLine(dir string) string {
	return "Takt: this session's scratch folder is " + dir + " ($TAKT_SCRATCH, and TMPDIR for your commands). Put temporary files, clones and worktrees there, never in a new folder under ~/.cache or /tmp: Takt removes it a few days after the session ends, and keeps a checkout whose work is on no remote."
}

// A launcher creates the folder before the provider issues a conversation ID.
// Reuse that marker, including its original PID, account and start time.
func launcherScratch(getenv func(string) string) string {
	root, id := scratch.Root(getenv), getenv("TAKT_AGENT_SESSION")
	if id == "" || getenv("TAKT_SCRATCH") != scratch.Dir(root, id) {
		return ""
	}
	return scratch.Seen(root, id, time.Now())
}

// openScratch makes the session's folder and, where the agent takes
// environment from its session hook (Claude Code's CLAUDE_ENV_FILE), sets
// TAKT_SCRATCH and TMPDIR for the commands it runs.
func openScratch(getenv func(string) string, in input, agent string, pid int) string {
	if getenv("TAKT_SCRATCH") == "off" || in.SessionID == "" {
		return ""
	}
	dir := launcherScratch(getenv)
	if dir == "" {
		var err error
		dir, err = scratch.Open(scratch.Root(getenv), scratch.Session{ID: in.SessionID, Agent: agent, PID: pid, Cwd: in.Cwd}, time.Now())
		if err != nil {
			return ""
		}
	}
	if envFile := getenv("CLAUDE_ENV_FILE"); envFile != "" {
		if f, err := os.OpenFile(envFile, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600); err == nil {
			q := "'" + strings.ReplaceAll(dir, "'", `'\''`) + "'"
			_, _ = f.WriteString("export TAKT_SCRATCH=" + q + "\nexport TMPDIR=" + q + "\n")
			_ = f.Close()
		}
	}
	return dir
}

// exists says whether a path is there; tests replace it.
var exists = func(p string) bool { _, err := os.Lstat(p); return err == nil }

// strayFolder is the folder command would make as a new entry of a shared
// temp or cache folder ("" for none): mkdir, git clone and git worktree
// add, with a path written out. An entry that is already there is some
// tool's own and stays allowed.
func strayFolder(command, cwd, home, scratchRoot string) string {
	for _, c := range parse(command) {
		for _, path := range madeFolders(c.texts()) {
			if strings.ContainsAny(path, "$`*?") {
				continue // not a path this reader can follow in a shell command
			}
			if top := strayPath(path, cwd, home, scratchRoot); top != "" {
				return top
			}
		}
	}
	return ""
}

// strayPath returns the first new entry in a shared temp or cache folder.
func strayPath(path, cwd, home, scratchRoot string) string {
	if path == "" {
		return ""
	}
	shared := []string{"/tmp", "/var/tmp"}
	if home != "" {
		shared = append(shared, filepath.Join(home, ".cache"))
	}
	switch {
	case path == "~" || strings.HasPrefix(path, "~/"):
		if home == "" {
			return ""
		}
		path = filepath.Join(home, path[1:])
	case !filepath.IsAbs(path):
		if cwd == "" {
			return ""
		}
		path = filepath.Join(cwd, path)
	}
	path = filepath.Clean(path)
	if scratchRoot != "" && (path == scratchRoot || strings.HasPrefix(path, scratchRoot+string(filepath.Separator))) {
		return ""
	}
	for _, dir := range shared {
		rel, err := filepath.Rel(dir, path)
		if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			continue
		}
		top := filepath.Join(dir, strings.Split(rel, string(filepath.Separator))[0])
		if !exists(top) {
			return top
		}
	}
	return ""
}

// madeFolders is the folders one simple command makes.
func madeFolders(w []string) []string {
	if len(w) < 2 {
		return nil
	}
	rest := func(from int, takesValue string) []string {
		var out []string
		for i := from; i < len(w); i++ {
			switch {
			case w[i] == "--":
			case strings.HasPrefix(w[i], "-"):
				if len(w[i]) == 2 && strings.Contains(takesValue, w[i][1:]) {
					i++
				}
			default:
				out = append(out, w[i])
			}
		}
		return out
	}
	switch filepath.Base(w[0]) {
	case "mkdir":
		return rest(1, "m")
	case "git":
		i := 1
		for i < len(w) && strings.HasPrefix(w[i], "-") { // git -C dir, -c k=v
			if w[i] == "-C" || w[i] == "-c" {
				i++
			}
			i++
		}
		switch {
		case i+1 < len(w) && w[i] == "worktree" && w[i+1] == "add":
			if a := rest(i+2, "bB"); len(a) > 0 {
				return a[:1]
			}
		case i < len(w) && w[i] == "clone":
			// The folder is the word after the repository; a long option's
			// value (--depth 1) comes before both.
			a := rest(i+1, "bcojJ")
			for k, v := range a {
				if strings.ContainsAny(v, ":/") || strings.HasSuffix(v, ".git") {
					if k+1 < len(a) {
						return a[k+1 : k+2]
					}
					break
				}
			}
		}
	}
	return nil
}

// strayReason is the deny for a command that would make stray.
func strayReason(stray, dir string) string {
	return "Takt: " + stray + " would leave a new entry that nothing ever removes. Make it in this session's scratch folder instead: " + dir + " ($TAKT_SCRATCH). Takt removes that a few days after the session ends, and keeps a checkout whose work is on no remote."
}
