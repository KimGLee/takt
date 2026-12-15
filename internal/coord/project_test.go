package coord

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"takt.now/takt/internal/container"
	"takt.now/takt/internal/gitship"

	"takt.now/takt/internal/model"
)

func gitRepo(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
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
	return dir
}

func TestShipProjectPicksContainerMacVMOrHere(t *testing.T) {
	state := t.TempDir()
	cases := []struct {
		name      string
		files     map[string]string
		features  []string
		container bool
		here      bool
	}{
		{"root Dockerfile", map[string]string{"Dockerfile": "FROM alpine\n"}, nil, true, false},
		{"darwin runs in a macOS VM", map[string]string{"Dockerfile": "FROM alpine\n"}, []string{"darwin"}, false, false},
		{"darwin without an image still ships", map[string]string{"README": "x"}, []string{"xcode"}, false, false},
		{"prepare runs in the image", map[string]string{"Dockerfile": "FROM alpine\n", "takt.yml": "prepare: bundle install\n"}, nil, true, false},
		{"takt.yml's Dockerfile wins", map[string]string{"ci.Dockerfile": "FROM alpine\n", "takt.yml": "image: ci.Dockerfile\n"}, nil, true, false},
		{"devcontainer wins", map[string]string{".devcontainer/devcontainer.json": `{"image": "alpine"}`, "takt.yml": "prepare: x\n"}, nil, true, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := gitRepo(t, tc.files)
			j := model.Job{Command: "cargo test", WorkDir: dir, Needs: model.Needs{Features: tc.features}}
			if _, err := ShipProject(context.Background(), NewClient(state), nil, &j); err != nil {
				t.Fatal(err)
			}
			if j.Here != tc.here {
				t.Fatalf("here=%v want %v", j.Here, tc.here)
			}
			if got := j.SnapshotRef != ""; got == tc.here {
				t.Fatalf("shipped=%v for here=%v", got, tc.here)
			}
			if got := j.Container != nil; got != tc.container {
				t.Fatalf("container=%v want %v (%+v)", got, tc.container, j.Container)
			}
		})
	}
}

func TestOutsideGitRequiresExplicitLocalExecution(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	for _, dir := range []string{home, filepath.Dir(home), t.TempDir()} {
		j := model.Job{Command: "true", WorkDir: dir}
		_, err := ShipProject(t.Context(), NewClient(t.TempDir()), nil, &j)
		if err == nil || j.Here || !strings.Contains(err.Error(), "--here") {
			t.Fatalf("job %+v err %v", j, err)
		}
		if notAProject(dir) && strings.Contains(err.Error(), "git init") {
			t.Fatal("suggested initializing the home directory")
		}
	}
}

// The installer's first job, from the home folder, showed on the dashboard
// as "newuser · newuser": the home folder's name as its project. A folder
// in no project names none; a folder in it still names itself.
func TestProjectOfAHomeFolderIsNone(t *testing.T) {
	home := filepath.Join(t.TempDir(), "newuser")
	if err := os.MkdirAll(filepath.Join(home, "webapp"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	for dir, want := range map[string]string{home: "", filepath.Dir(home): "", filepath.Join(home, "webapp"): "webapp", "": ""} {
		if got := ProjectOf(dir); got != want {
			t.Errorf("ProjectOf(%q) = %q, want %q", dir, got, want)
		}
	}
}

// On a machine without git, "Run git init there" can't work: the note says
// git is missing and how to install it.
func TestShipProjectSaysGitIsMissing(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PATH", t.TempDir())
	ctx := t.Context()
	j := model.Job{Command: "true", WorkDir: dir}
	if _, err := ShipProject(ctx, NewClient(t.TempDir()), nil, &j); err == nil || !strings.Contains(err.Error(), "git isn't installed on this machine") || j.Here {
		t.Fatalf("missing Git: %v", err)
	}
	j = model.Job{Command: "cmd /c ver", WorkDir: dir, Needs: model.Needs{Features: []string{"windows"}}}
	if _, err := ShipProject(ctx, NewClient(t.TempDir()), nil, &j); err == nil || !strings.Contains(err.Error(), "git isn't installed on this machine") {
		t.Fatalf("a Windows job: %v", err)
	}
}

func TestNoImageRequiresSandbox(t *testing.T) {
	dir := gitRepo(t, map[string]string{"README": "x"})
	for _, available := range []bool{false, true} {
		var fleet []model.Machine
		if available {
			fleet = []model.Machine{{OS: "linux", Features: []string{"linux-sandbox", "mxc"}}}
		}
		ctx, notes := WithNotes(t.Context())
		j := model.Job{Command: "go test ./...", WorkDir: dir}
		_, err := ShipProject(ctx, NewClient(t.TempDir()), fleet, &j)
		if (err == nil) != available || j.Here || !j.Needs.Sandbox() || (j.SnapshotRef != "") != available {
			t.Fatalf("available=%v job=%+v err=%v", available, j, err)
		}
		text := strings.Join(notes.Lines(), " ")
		if !strings.Contains(text, "MXC") || !strings.Contains(text, container.AddImage) {
			t.Errorf("notes %q", text)
		}
	}
}

// A Windows job ships its checkout for a Windows VM: never into the
// project's Linux image, without the project's POSIX prepare step, and
// never --here on whatever machine submitted it.
func TestShipProjectSendsWindowsJobsToAVM(t *testing.T) {
	dir := gitRepo(t, map[string]string{"Dockerfile": "FROM alpine\n", "takt.yml": "prepare: bundle install\n"})
	j := model.Job{Command: "cmd /c ver", WorkDir: dir, Needs: model.Needs{Features: []string{"windows"}}}
	if _, err := ShipProject(context.Background(), NewClient(t.TempDir()), nil, &j); err != nil {
		t.Fatal(err)
	}
	if j.Container != nil || j.Here || j.SnapshotRef == "" || j.PrepareCmd != "" {
		t.Fatalf("container=%v here=%v snapshot=%q prepare=%q", j.Container != nil, j.Here, j.SnapshotRef, j.PrepareCmd)
	}
	plain := model.Job{Command: "cmd /c ver", WorkDir: t.TempDir(), Needs: model.Needs{Features: []string{"windows"}}}
	if _, err := ShipProject(context.Background(), NewClient(t.TempDir()), nil, &plain); err == nil || plain.Here || !strings.Contains(err.Error(), "git init") {
		t.Fatalf("outside git: here=%v err=%v", plain.Here, err)
	}
}

func TestPrepareGoesIntoTheImageJob(t *testing.T) {
	dir := gitRepo(t, map[string]string{"Dockerfile": "FROM alpine\n", "takt.yml": "prepare: bundle install\n"})
	j := model.Job{Command: "bundle exec rspec", WorkDir: dir}
	if _, err := ShipProject(context.Background(), NewClient(t.TempDir()), nil, &j); err != nil {
		t.Fatal(err)
	}
	if j.Container == nil || j.PrepareCmd != "bundle install" {
		t.Fatalf("container=%v prepare=%q", j.Container != nil, j.PrepareCmd)
	}
	// It names the build the worker tags, so the registry keeps it meanwhile.
	if want := container.ImageHash(dir, j.Container); j.Container.ImageHash == "" || j.Container.ImageHash != want {
		t.Fatalf("image hash %q, want %q", j.Container.ImageHash, want)
	}
}

// A takt.yml job gets the project's secrets and its own; any other job only
// the project's. The image takt.yml names is the one the job runs in.
func TestShipProjectReadsTaktYML(t *testing.T) {
	t.Setenv("TAKT_TEST_SHARED", "s")
	t.Setenv("TAKT_TEST_OWN", "o")
	yml := "image: ci.Dockerfile\nprepare: bin/setup\nsecrets: [TAKT_TEST_SHARED]\njobs:\n  test:\n    run: go test ./...\n    secrets: { OWN: $TAKT_TEST_OWN }\n"
	dir := gitRepo(t, map[string]string{"ci.Dockerfile": "FROM alpine\n", "takt.yml": yml})
	for named, want := range map[string]string{"test": "OWN,TAKT_TEST_SHARED", "": "TAKT_TEST_SHARED"} {
		j := model.Job{Command: "go test ./...", WorkDir: dir, NamedJob: named}
		if _, err := ShipProject(context.Background(), NewClient(t.TempDir()), nil, &j); err != nil {
			t.Fatal(err)
		}
		if j.Container == nil || j.Container.Dockerfile != "ci.Dockerfile" || j.PrepareCmd != "bin/setup" {
			t.Fatalf("%q: container %+v prepare %q", named, j.Container, j.PrepareCmd)
		}
		if got := strings.Join(j.SecretNames, ","); got != want {
			t.Fatalf("%q: secrets %s, want %s", named, got, want)
		}
	}
}

func TestTheDefaultBranchShipsWithTheSnapshot(t *testing.T) {
	dir := gitRepo(t, map[string]string{"Dockerfile": "FROM alpine\n"})
	git := func(d string, args ...string) string {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = d
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	origin := filepath.Join(t.TempDir(), "origin.git")
	git(dir, "init", "-q", "--bare", origin)
	git(dir, "branch", "-M", "main")
	git(dir, "remote", "add", "origin", origin)
	git(dir, "push", "-q", "origin", "main")
	git(dir, "fetch", "-q", "origin")
	git(dir, "remote", "set-head", "origin", "main")
	mainSHA := git(dir, "rev-parse", "origin/main")
	_ = os.WriteFile(filepath.Join(dir, "work.txt"), []byte("uncommitted"), 0o644)

	state := t.TempDir()
	j := model.Job{ID: "j1", Command: "true", WorkDir: dir}
	if _, err := ShipProject(context.Background(), NewClient(state), nil, &j); err != nil {
		t.Fatal(err)
	}
	if j.BaseBranch != "main" || j.BaseRef == "" {
		t.Fatalf("base %q %q", j.BaseBranch, j.BaseRef)
	}
	bare := filepath.Join(state, "repos", j.RepoID+".git")
	cache := t.TempDir()
	work, _, err := gitship.WorkerClone(cache, j.RepoID, bare, j.SnapshotRef, j.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := gitship.SetBase(cache, j.RepoID, bare, j.BaseRef, j.BaseBranch, work); err != nil {
		t.Fatal(err)
	}
	if got := git(work, "rev-parse", "origin/main"); got != mainSHA {
		t.Fatalf("origin/main is %s, want %s", got, mainSHA)
	}
	if got := git(work, "rev-parse", "--abbrev-ref", "origin/HEAD"); got != "origin/main" {
		t.Fatalf("origin/HEAD -> %s", got)
	}
}

func TestShipProjectPreservesExecutionBoundary(t *testing.T) {
	client := NewClient(t.TempDir())
	j := model.Job{WorkDir: t.TempDir(), Needs: model.Needs{Features: []string{"xcode"}}}
	if _, err := ShipProject(context.Background(), client, nil, &j); err == nil || j.Here || !strings.Contains(err.Error(), "git init") {
		t.Fatalf("macOS without a checkout: here=%v err=%v", j.Here, err)
	}
	dir := gitRepo(t, map[string]string{"Dockerfile": "FROM alpine\n"})
	// A nested, unborn repository cannot be added to the snapshot.
	if out, err := exec.Command("git", "-C", dir, "init", "-q", "unborn").CombinedOutput(); err != nil {
		t.Fatalf("git init: %v %s", err, out)
	}
	for _, features := range [][]string{nil, {"darwin"}, {"windows-vm"}} {
		j := model.Job{WorkDir: dir, Needs: model.Needs{Features: features}}
		if _, err := ShipProject(context.Background(), client, nil, &j); err == nil || j.Here || !strings.Contains(err.Error(), "snapshot") {
			t.Errorf("%v snapshot failure: here=%v err=%v", features, j.Here, err)
		}
	}
}

func TestInvalidProjectCannotBypassWindowsSetup(t *testing.T) {
	dir := gitRepo(t, map[string]string{"takt.yml": "windows: [\n"})
	j := model.Job{WorkDir: dir, Needs: model.Needs{Features: []string{"windows"}}}
	if _, err := ShipProject(context.Background(), NewClient(t.TempDir()), nil, &j); err == nil || !strings.Contains(err.Error(), "takt.yml") || j.Here || j.SnapshotRef != "" {
		t.Fatalf("invalid config: here=%v ref=%q err=%v", j.Here, j.SnapshotRef, err)
	}
}

func TestExplicitWindowsVMNeverRunsInPlace(t *testing.T) {
	for _, j := range []model.Job{
		{Here: true, Needs: model.Needs{Features: []string{"windows-vm"}}},
		{Needs: model.Needs{Features: []string{"windows-native", "windows-vm"}}},
	} {
		if err := placeByNeeds(&j, "pc"); err == nil {
			t.Errorf("accepted conflicting placement: %+v", j.Needs)
		}
	}
}

func TestExecutionPolicyShipment(t *testing.T) {
	for _, tc := range []struct {
		mode                   string
		image, container, fail bool
	}{
		{"native", true, false, false}, {"sandbox", false, false, false}, {"isolated", false, false, true}, {"isolated", true, true, false}, {"auto", true, true, false},
	} {
		files := map[string]string{"takt.yml": "prepare: echo ready\n"}
		if tc.image {
			files["Dockerfile"] = "FROM alpine\n"
		}
		j := model.Job{WorkDir: gitRepo(t, files), Isolation: tc.mode}
		_, err := ShipProject(t.Context(), NewClient(t.TempDir()), nil, &j)
		if (err != nil) != tc.fail || j.Here || (j.Container != nil) != tc.container || (!tc.fail && (j.SnapshotRef == "" || j.PrepareCmd == "")) {
			t.Errorf("%+v: %v %+v", tc, err, j)
		}
	}
}

func TestShipReportsUnreachableCoordinatorBeforeMissingSandbox(t *testing.T) {
	j := model.Job{WorkDir: t.TempDir(), Command: "true"}
	err := NewClient(t.TempDir()).Ship(t.Context(), &j)
	if !Unreachable(err) || !strings.Contains(err.Error(), "coordinator capabilities") || j.SnapshotRef != "" {
		t.Fatalf("ship: %v, ref=%q", err, j.SnapshotRef)
	}
}
