package scratch

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func git(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false"}, args...)...)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func TestSweepRemovesOnlyFoldersOfSessionsLongOver(t *testing.T) {
	root := t.TempDir()
	now := time.Now()
	old := now.Add(-KeepFor - time.Hour)
	alive = func(pid int, _ time.Time) bool { return pid == 7 }
	t.Cleanup(func() { alive = processAlive })

	open := func(id string, pid int, seen time.Time) string {
		dir, err := Open(root, Session{ID: id, PID: pid}, seen)
		if err != nil {
			t.Fatal(err)
		}
		_ = os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("x"), 0o644)
		_ = os.Chtimes(filepath.Join(dir, marker), seen, seen)
		return dir
	}
	over := open("over", 1001, old)
	running := open("running", 7, old)  // not seen for days, but its agent is still there
	recent := open("recent", 1002, now) // ended a moment ago: may be resumed
	stranger := filepath.Join(root, "stranger")
	_ = os.MkdirAll(stranger, 0o755) // no marker: not Takt's to remove

	dry := Sweep(root, now, true)
	if len(dry) != 1 || dry[0].Dir != over || !dry[0].Removed {
		t.Fatalf("dry run: %+v", dry)
	}
	if _, err := os.Stat(over); err != nil {
		t.Fatal("a dry run removed a folder")
	}
	got := Sweep(root, now, false)
	if len(got) != 1 || got[0].Dir != over || !got[0].Removed {
		t.Fatalf("sweep: %+v", got)
	}
	if _, err := os.Stat(over); !os.IsNotExist(err) {
		t.Fatal("the folder of a session long over is still there")
	}
	for _, d := range []string{running, recent, stranger} {
		if _, err := os.Stat(d); err != nil {
			t.Fatalf("%s went", filepath.Base(d))
		}
	}
}

func TestSweepKeepsWorkThatExistsNowhereElse(t *testing.T) {
	root := t.TempDir()
	now := time.Now()
	old := now.Add(-KeepFor - time.Hour)
	alive = func(int, time.Time) bool { return false }
	t.Cleanup(func() { alive = processAlive })

	origin := filepath.Join(t.TempDir(), "origin.git")
	if out, err := exec.Command("git", "init", "-q", "--bare", origin).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	clone := func(id string) (dir, tree string) {
		dir, err := Open(root, Session{ID: id, PID: 1}, old)
		if err != nil {
			t.Fatal(err)
		}
		tree = filepath.Join(dir, "work", "repo")
		_ = os.MkdirAll(filepath.Dir(tree), 0o755)
		if out, err := exec.Command("git", "clone", "-q", origin, tree).CombinedOutput(); err != nil {
			t.Fatalf("%v %s", err, out)
		}
		_ = os.Chtimes(filepath.Join(dir, marker), old, old)
		return dir, tree
	}
	// Give origin one commit, pushed from a first clone.
	seedDir, seed := clone("seed")
	_ = os.WriteFile(filepath.Join(seed, "a"), []byte("a"), 0o644)
	git(t, seed, "add", "a")
	git(t, seed, "commit", "-q", "-m", "a")
	git(t, seed, "push", "-q", "origin", "HEAD")

	_, dirty := clone("dirty")
	_ = os.WriteFile(filepath.Join(dirty, "new"), []byte("n"), 0o644)
	_, ahead := clone("ahead")
	_ = os.WriteFile(filepath.Join(ahead, "b"), []byte("b"), 0o644)
	git(t, ahead, "add", "b")
	git(t, ahead, "commit", "-q", "-m", "b")

	got := map[string]Swept{}
	for _, s := range Sweep(root, now, false) {
		got[filepath.Base(s.Dir)] = s
	}
	if !got["seed"].Removed {
		t.Fatalf("a clean, pushed checkout stayed: %+v", got["seed"])
	}
	if _, err := os.Stat(seedDir); !os.IsNotExist(err) {
		t.Fatal("seed is still there")
	}
	if s := got["dirty"]; s.Removed || !strings.Contains(s.Kept, "uncommitted") {
		t.Fatalf("dirty: %+v", s)
	}
	if s := got["ahead"]; s.Removed || !strings.Contains(s.Kept, "no remote") {
		t.Fatalf("ahead: %+v", s)
	}
}

func TestSeenAndDir(t *testing.T) {
	root := t.TempDir()
	if d := Dir(root, "445f92d6-7f29-4be4-885a-cf52b2d5a6cf"); filepath.Base(d) != "445f92d67f29" {
		t.Fatalf("dir %s", d)
	}
	if Dir(root, "../..") != "" || Dir("", "abc") != "" {
		t.Fatal("a name with nothing usable got a folder")
	}
	if Seen(root, "abc", time.Now()) != "" {
		t.Fatal("a session with no folder was seen")
	}
	dir, _ := Open(root, Session{ID: "abc"}, time.Now().Add(-time.Hour))
	if Seen(root, "abc", time.Now()) != dir {
		t.Fatal("its folder wasn't found")
	}
}

func TestDetachedJobLease(t *testing.T) {
	root := t.TempDir()
	now := time.Now()
	dir, err := Open(root, Session{ID: "ended"}, now)
	if err != nil {
		t.Fatal(err)
	}
	if err := Lease(root, filepath.Join(dir, "checkout"), "job1"); err != nil {
		t.Fatal(err)
	}
	later := now.Add(KeepFor + time.Hour)
	for _, active := range []ActiveJobs{nil, func() (map[string]bool, error) { return nil, os.ErrDeadlineExceeded }, func() (map[string]bool, error) { return map[string]bool{"job1": true}, nil }} {
		if got := SweepWithJobs(root, later, false, active); len(got) != 1 || got[0].Removed || got[0].Kept == "" {
			t.Fatalf("unprotected: %+v", got)
		}
	}
	if got := SweepWithJobs(root, later, false, func() (map[string]bool, error) { return nil, nil }); len(got) != 1 || !got[0].Removed {
		t.Fatalf("not released: %+v", got)
	}
}

func TestLeaseReferences(t *testing.T) {
	root := t.TempDir()
	a, err := Open(root, Session{ID: "first"}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	b, err := Open(root, Session{ID: "second"}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if err := LeaseReferences(root, "job", "cat '"+filepath.Join(a, "one")+"' '"+b+"'", "TMPDIR="+b); err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{a, b} {
		if _, err := os.Stat(filepath.Join(dir, ".takt-job-job")); err != nil {
			t.Fatal(err)
		}
	}
}

func TestOnlyOwnSessionFolders(t *testing.T) {
	root := t.TempDir()
	now := time.Now()
	session := Session{ID: "abcdefghijkl-first", Agent: "pi", PID: os.Getpid(), Account: "work"}
	dir, err := Open(root, session, now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Open(root, Session{ID: "abcdefghijkl-other"}, now); err == nil {
		t.Fatal("overwrote a different session")
	}
	foreign := Dir(root, "foreign")
	if err := os.Mkdir(foreign, 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(root, Session{ID: "foreign"}, now); err == nil {
		t.Fatal("claimed foreign folder")
	}
	if _, err := Open(root, Session{ID: "old"}, now.Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	list, err := List(root)
	if err != nil || len(list) != 2 || list[0].Dir != dir || !list[0].Active || list[0].Account != "work" || list[1].Active {
		t.Fatalf("list %+v, %v", list, err)
	}
	if Seen(root, "abcdefghijkl-other", now) != "" {
		t.Fatal("updated a colliding marker")
	}
}
