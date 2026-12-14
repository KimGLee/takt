package hook

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStrayFolder(t *testing.T) {
	old := exists
	exists = func(p string) bool {
		return p == "/home/u/.cache/ms-playwright" || p == "/tmp/claude-1000" || p == "/home/u/.cache/takt"
	}
	t.Cleanup(func() { exists = old })
	root := "/home/u/.cache/takt/scratch"
	for command, want := range map[string]string{
		"mkdir -p ~/.cache/cww-newchat/shots":                       "/home/u/.cache/cww-newchat",
		"mkdir /tmp/work && cd /tmp/work":                           "/tmp/work",
		"git worktree add -b fix /home/u/.cache/zf-fix origin/main": "/home/u/.cache/zf-fix",
		"git -C /home/u/Code/x worktree add ../../.cache/x-wt":      "/home/u/.cache/x-wt",
		"git clone --depth 1 https://example.com/r.git /tmp/r":      "/tmp/r",
		"cd /x; mkdir -m 700 /var/tmp/build":                        "/var/tmp/build",
		"mkdir -p ~/.cache/ms-playwright/chromium":                  "", // a tool's own cache, already there
		"mkdir -p /tmp/claude-1000/s/1/scratchpad/x":                "",
		"mkdir -p /home/u/.cache/takt/scratch/abc/work":             "",
		"mkdir -p build/out":                                        "", // in the project
		"mkdir -p \"$TAKT_SCRATCH/work\"":                           "",
		"git clone https://example.com/r.git":                       "",
		"echo mkdir /tmp/nope":                                      "",
		"git worktree add ../x-wt":                                  "",
	} {
		if got := strayFolder(command, "/home/u/Code/x", "/home/u", root); got != want {
			t.Errorf("%s: stray %q, want %q", command, got, want)
		}
	}
}

func TestSessionGetsAScratchFolderAndStrayFoldersAreTurnedAway(t *testing.T) {
	home, root := t.TempDir(), filepath.Join(t.TempDir(), "scratch")
	envFile := filepath.Join(t.TempDir(), "env")
	env := map[string]string{"HOME": home, "TAKT_SCRATCH_DIR": root, "CLAUDE_ENV_FILE": envFile}
	getenv := func(k string) string { return env[k] }
	_ = os.MkdirAll(filepath.Join(home, ".cache"), 0o755)

	swept := 0
	var out bytes.Buffer
	SessionStart(strings.NewReader(`{"hook_event_name":"SessionStart","session_id":"abc123","cwd":"`+home+`"}`), &out, getenv,
		Session{Agent: func() (string, int) { return "claude", os.Getpid() }, Sweep: func() { swept++ }})
	dir := filepath.Join(root, "abc123")
	if !strings.Contains(out.String(), dir) || swept != 1 {
		t.Fatalf("the session wasn't told its folder (swept %d): %s", swept, out.String())
	}
	if b, _ := os.ReadFile(envFile); !strings.Contains(string(b), "export TAKT_SCRATCH='"+dir+"'") || !strings.Contains(string(b), "export TMPDIR='"+dir+"'") {
		t.Fatalf("env file: %s", b)
	}

	pre := func(session, command string) hookOutput {
		in, _ := json.Marshal(map[string]any{"hook_event_name": "PreToolUse", "tool_name": "Bash", "session_id": session, "cwd": home,
			"tool_input": map[string]string{"command": command}})
		var buf bytes.Buffer
		PreTool(bytes.NewReader(in), &buf, getenv)
		var o output
		_ = json.Unmarshal(buf.Bytes(), &o)
		return o.HookSpecificOutput
	}
	if o := pre("abc123", "mkdir -p ~/.cache/task-shots"); o.PermissionDecision != "deny" || !strings.Contains(o.PermissionDecisionReason, dir) {
		t.Fatalf("a stray folder went through: %+v", o)
	}
	if o := pre("abc123", "mkdir -p "+dir+"/shots"); o.PermissionDecision != "" {
		t.Fatalf("a folder in the scratch folder was turned away: %+v", o)
	}
	// A session Takt gave no folder has nowhere to be sent: it runs as before.
	if o := pre("other", "mkdir -p ~/.cache/task-shots"); o.PermissionDecision != "" {
		t.Fatalf("a session with no scratch folder was turned away: %+v", o)
	}
	env["TAKT_SCRATCH"] = "off"
	if o := pre("abc123", "mkdir -p ~/.cache/task-shots"); o.PermissionDecision != "" {
		t.Fatalf("turned away with scratch folders off: %+v", o)
	}
}
