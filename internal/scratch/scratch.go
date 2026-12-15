// Package scratch gives each coding agent session a folder of its own for
// temporary files, clones and worktrees, and removes it once the session
// is over. Agents left to themselves make a new folder under ~/.cache or
// /tmp per task and never remove it.
package scratch

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const (
	// KeepFor is how long a session's folder stays after the session was
	// last seen, so a session resumed the next day finds its files.
	KeepFor = 3 * 24 * time.Hour
	// marker is the file in a session's folder that says whose it is.
	marker = ".takt-session"
	// gitDepth is how deep under a folder checkouts are looked for.
	gitDepth = 5
)

// Session is what the marker records.
type Session struct {
	Account string    `json:"account,omitempty"`
	ID      string    `json:"session"`
	Agent   string    `json:"agent,omitempty"`
	PID     int       `json:"pid,omitempty"`
	Cwd     string    `json:"cwd,omitempty"`
	Since   time.Time `json:"since"`
}

// Root is the folder the sessions' folders live in: TAKT_SCRATCH_DIR, else
// takt/scratch in the person's cache folder. "" when there is neither.
func Root(getenv func(string) string) string {
	if d := getenv("TAKT_SCRATCH_DIR"); d != "" {
		return d
	}
	if d := getenv("XDG_CACHE_HOME"); d != "" {
		return filepath.Join(d, "takt", "scratch")
	}
	d, err := os.UserCacheDir()
	if err != nil {
		return ""
	}
	return filepath.Join(d, "takt", "scratch")
}

// Dir is session id's folder under root: a short name, since tools put
// sockets under a temp folder and a socket's path is short.
func Dir(root, id string) string {
	name := strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, id)
	if root == "" || name == "" {
		return ""
	}
	if len(name) > 12 {
		name = name[:12]
	}
	return filepath.Join(root, name)
}

// Open makes s's folder under root, or takes it up again, and returns it.
func Open(root string, s Session, now time.Time) (string, error) {
	dir := Dir(root, s.ID)
	if dir == "" {
		return "", os.ErrInvalid
	}
	if err := os.MkdirAll(root, 0700); err != nil {
		return "", err
	}
	s.Since = now
	if err := os.Mkdir(dir, 0700); err != nil {
		if !os.IsExist(err) {
			return "", err
		}
		// Never claim an unrelated directory or follow a link, even when the
		// shortened name happens to match a new session.
		info, err := os.Lstat(dir)
		if err != nil || !info.IsDir() {
			return "", os.ErrInvalid
		}
		old, ok := read(dir)
		if !ok || old.ID != s.ID {
			return "", os.ErrExist
		}
		if !old.Since.IsZero() {
			s.Since = old.Since
		}
	}
	b, _ := json.Marshal(s)
	if err := os.WriteFile(filepath.Join(dir, marker), b, 0o600); err != nil {
		return "", err
	}
	return dir, nil
}

// Seen notes that session id is at work, and returns its folder: "" when
// it has none.
func Seen(root, id string, now time.Time) string {
	dir := Dir(root, id)
	if dir == "" {
		return ""
	}
	if info, err := os.Lstat(dir); err != nil || !info.IsDir() {
		return ""
	}
	if s, ok := read(dir); !ok || s.ID != id {
		return ""
	}
	if os.Chtimes(filepath.Join(dir, marker), now, now) != nil {
		return ""
	}
	return dir
}

func read(dir string) (Session, bool) {
	if st, err := os.Lstat(filepath.Join(dir, marker)); err != nil || !st.Mode().IsRegular() || st.Size() > 65536 {
		return Session{}, false
	}
	var s Session
	b, err := os.ReadFile(filepath.Join(dir, marker))
	if err != nil || json.Unmarshal(b, &s) != nil {
		return s, false
	}
	return s, true
}

// Swept is what a sweep did with one session's folder.
type Swept struct {
	Dir     string `json:"dir"`
	Removed bool   `json:"removed"`
	// Kept says why an expired folder stays: work in it exists nowhere else.
	Kept string `json:"kept,omitempty"`
}

// alive says whether the process is still there; tests replace it.
var alive = processAlive

// Sweep removes the folders under root whose session is over and was last
// seen KeepFor ago, and reports them with those it kept for their work.
// Folders of live or recent sessions aren't mentioned. With dry it removes
// nothing.
func Sweep(root string, now time.Time, dry bool) []Swept {
	return SweepWithJobs(root, now, dry, nil)
}

func SweepWithJobs(root string, now time.Time, dry bool, active ActiveJobs) []Swept {
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil
	}
	var out []Swept
	for _, e := range entries {
		dir := filepath.Join(root, e.Name())
		if !e.IsDir() {
			continue
		}
		s, ok := read(dir)
		if !ok || Dir(root, s.ID) != dir {
			continue // not a session's folder: not Takt's to remove
		}
		st, err := os.Stat(filepath.Join(dir, marker))
		if err != nil {
			continue
		}
		if s.PID > 0 && alive(s.PID, s.Since) {
			if !dry {
				_ = os.Chtimes(filepath.Join(dir, marker), now, now)
			}
			continue
		}
		if now.Sub(st.ModTime()) < KeepFor {
			continue
		}
		if why := leaseReason(dir, active); why != "" {
			out = append(out, Swept{Dir: dir, Kept: why})
			continue
		}
		if why := unsavedWork(dir); why != "" {
			out = append(out, Swept{Dir: dir, Kept: why})
			continue
		}
		if !dry {
			makeWritable(dir)
			if err := os.RemoveAll(dir); err != nil {
				out = append(out, Swept{Dir: dir, Kept: "couldn't remove it: " + err.Error()})
				continue
			}
		}
		out = append(out, Swept{Dir: dir, Removed: true})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Dir < out[j].Dir })
	return out
}

// makeWritable lets RemoveAll into folders a tool left read-only (Go's
// module cache, an unpacked root filesystem).
func makeWritable(dir string) {
	_ = filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err == nil && d.IsDir() {
			_ = os.Chmod(p, 0o700)
		}
		return nil
	})
}

// unsavedWork says what under dir exists nowhere else: a checkout with
// uncommitted changes, or with commits on no remote. "" when there is none.
func unsavedWork(dir string) string {
	why := ""
	base := strings.Count(dir, string(filepath.Separator))
	_ = filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err != nil || why != "" {
			return filepath.SkipDir
		}
		if d.Name() != ".git" {
			if d.IsDir() && strings.Count(p, string(filepath.Separator))-base >= gitDepth {
				return filepath.SkipDir
			}
			return nil
		}
		tree := filepath.Dir(p)
		rel, _ := filepath.Rel(dir, tree)
		// A worktree shares its repository's branches: only its own counts.
		revs := []string{"--branches"}
		if !d.IsDir() {
			revs = []string{"HEAD"}
		}
		switch {
		case gitSays(tree, "status", "--porcelain") != "":
			why = "uncommitted changes in " + rel
		case gitSays(tree, append([]string{"log", "--oneline", "-1"}, append(revs, "--not", "--remotes")...)...) != "":
			why = "commits that are on no remote in " + rel
		}
		if d.IsDir() {
			return filepath.SkipDir
		}
		return nil
	})
	return why
}

// gitSays is git's output in tree. A git that fails counts as work to
// keep: better a folder too many than a commit lost.
func gitSays(tree string, args ...string) string {
	cmd := exec.Command("git", append([]string{"-C", tree}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_OPTIONAL_LOCKS=0")
	out, err := cmd.Output()
	if err != nil {
		return "git failed"
	}
	return strings.TrimSpace(string(out))
}
