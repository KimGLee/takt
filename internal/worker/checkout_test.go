package worker

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"takt.now/takt/internal/gitship"
	"takt.now/takt/internal/model"
)

func gitInit(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for rel, body := range files {
		p := filepath.Join(dir, rel)
		_ = os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, args := range [][]string{{"init", "-q"}, {"add", "-A"}, {"-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false", "commit", "-qm", "init"}} {
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
}

// withJob ships an app at <base>/apps/app and a library at <base>/lib with
// an uncommitted change into a coordinator's repos folder, as takt run
// --with ../../lib does, and gives the job's request.
func withJob(t *testing.T) (req ExecRequest, remote string) {
	base := t.TempDir()
	app, lib := filepath.Join(base, "apps", "app"), filepath.Join(base, "lib")
	gitInit(t, app, map[string]string{"run.sh": "cat ../../lib/version\n"})
	gitInit(t, lib, map[string]string{"version": "committed\n"})
	if err := os.WriteFile(filepath.Join(lib, "version"), []byte("uncommitted\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	repoPath, places, err := gitship.Layout(app, []string{lib})
	if err != nil {
		t.Fatal(err)
	}
	repos := t.TempDir()
	ref := "refs/takt/snap-1"
	ship := func(dir string) string {
		sha, err := gitship.SnapshotCommit(dir)
		if err != nil {
			t.Fatal(err)
		}
		id := gitship.RepoID(dir)
		if err := gitship.PushSnapshot(dir, filepath.Join(repos, id+".git"), ref, sha); err != nil {
			t.Fatal(err)
		}
		return id
	}
	req = ExecRequest{JobID: "job-1", RepoID: ship(app), SnapshotRef: ref, RepoPath: repoPath,
		With: []model.WithRepo{{Path: places[0], RepoID: ship(lib), SnapshotRef: ref}}}
	return req, filepath.Join(repos, req.RepoID+".git")
}
