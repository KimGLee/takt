package herdr

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// A plan carries identities and layout, never commands, terminal output,
// environment variables or permission flags from the old session.
type Plan struct {
	Session string `json:"session"`
	Panes   []Pane `json:"panes"`
}
type Pane struct {
	ID      string `json:"pane"`
	Space   string `json:"space"`
	Tab     string `json:"tab"`
	Name    string `json:"name"`
	Dir     string `json:"cwd"`
	Program string `json:"program"`
	Resume  string `json:"resume"`
}

type snapshot struct {
	Tabs []struct {
		ID    string `json:"tab_id"`
		Label string
	}
	Panes []struct {
		ID         string `json:"pane_id"`
		Tab        string `json:"tab_id"`
		Workspace  string `json:"workspace_id"`
		Cwd, Agent string
		Session    struct{ Agent, Kind, Value string } `json:"agent_session"`
	}
}

func tui(ctx context.Context, session string, out any, args ...string) error {
	ctx, stop := context.WithTimeout(ctx, 10*time.Second)
	defer stop()
	if session != "" {
		args = append([]string{"--session", session}, args...)
	}
	cmd := exec.CommandContext(ctx, "herdr", args...)
	data, err := cmd.Output()
	if err != nil {
		return fmt.Errorf("read Herdr TUI: %w", err)
	}
	var response struct{ Result json.RawMessage }
	if err = json.Unmarshal(data, &response); err != nil {
		return err
	}
	return json.Unmarshal(response.Result, out)
}

func shell(name string) bool {
	switch name {
	case "sh", "bash", "zsh", "fish", "nu", "pwsh":
		return true
	}
	return false
}

func foregroundShell(ctx context.Context, session, pane string) string {
	var r struct {
		Info struct {
			PID       int `json:"shell_pid"`
			Processes []struct {
				PID  int
				Name string
			} `json:"foreground_processes"`
		} `json:"process_info"`
	}
	if tui(ctx, session, &r, "pane", "process-info", "--pane", pane) != nil {
		return ""
	}
	ps := r.Info.Processes
	if len(ps) != 1 || ps[0].PID != r.Info.PID || !shell(ps[0].Name) {
		return ""
	}
	return ps[0].Name
}

var (
	invalidChars = regexp.MustCompile(`[^a-z0-9_-]+`)
	terminalName = regexp.MustCompile(`^[a-z0-9_-]{1,32}$`)
	resumeID     = regexp.MustCompile(`(?i)^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$`)
	spaceID      = regexp.MustCompile(`^sp[0-9a-f]{32}$`)
	tabID        = regexp.MustCompile(`^tb[0-9a-f]{32}$`)
)

func layoutID(ids map[string]string, key, prefix string) string {
	if ids[key] == "" {
		var b [16]byte
		rand.Read(b[:])
		ids[key] = prefix + hex.EncodeToString(b[:])
	}
	return ids[key]
}

// Inspect reads only live TUI metadata. A process like a development
// server is not a shell and must never be relaunched from its argv.
func Inspect(ctx context.Context, session string, w io.Writer) (Plan, error) {
	plan := Plan{Session: session}
	var r struct{ Snapshot snapshot }
	if err := tui(ctx, session, &r, "api", "snapshot"); err != nil {
		return plan, err
	}
	labels, spaces, tabs := map[string]string{}, map[string]string{}, map[string]string{}
	for _, tab := range r.Snapshot.Tabs {
		labels[tab.ID] = tab.Label
	}
	names := map[string]bool{}
	for _, p := range r.Snapshot.Panes {
		a := p.Agent
		if a == "" {
			a = foregroundShell(ctx, session, p.ID)
		}
		if a != "claude" && a != "codex" && !shell(a) {
			fmt.Fprintf(w, "%s skipped (unsupported or busy program)\n", p.ID)
			continue
		}
		name := strings.Trim(invalidChars.ReplaceAllString(strings.ToLower(labels[p.Tab]), "-"), "-_")
		if name == "" {
			name = a
		}
		if shell(a) {
			name += "-shell"
		}
		base := name[:min(len(name), 24)]
		name = base
		for i := 2; names[name]; i++ {
			name = fmt.Sprintf("%s-%d", base, i)
		}
		names[name] = true
		item := Pane{ID: p.ID, Program: a, Dir: p.Cwd, Name: name, Space: layoutID(spaces, p.Workspace, "sp"), Tab: layoutID(tabs, p.Tab, "tb")}
		if p.Session.Kind == "id" && p.Session.Agent == a && resumeID.MatchString(p.Session.Value) {
			item.Resume = p.Session.Value
		}
		plan.Panes = append(plan.Panes, item)
	}
	return plan, nil
}

// Pane IDs can recur in other TUI sessions. Use the original agent
// conversation as the identity when available.
func (p Pane) identity(session string) string {
	key := session + "\x00" + p.ID
	if p.Resume != "" {
		key = p.Program + "\x00" + p.Resume
	}
	return fmt.Sprintf("takt.migration=%x", sha256.Sum256([]byte(key)))
}

func (p Pane) args(takt, session string) ([]string, error) {
	if p.ID == "" || strings.ContainsAny(p.ID, "=\r\n") || !spaceID.MatchString(p.Space) || !tabID.MatchString(p.Tab) || !terminalName.MatchString(p.Name) || !filepath.IsAbs(p.Dir) {
		return nil, errors.New("invalid pane, desktop layout, terminal name or working directory")
	}
	args := []string{
		"run", "--bg", "--keep", "--no-parent", "--name", p.Name, "--cwd", p.Dir,
		"--label", p.identity(session), "--label", "herdr-pane=" + p.ID,
		"--label", "herdr.space=" + p.Space, "--label", "herdr.tab=" + p.Tab,
		"--json", "--",
	}
	if shell(p.Program) {
		return append(args, p.Program), nil
	}
	if p.Program != "claude" && p.Program != "codex" {
		return nil, errors.New("unsupported agent")
	}
	if !resumeID.MatchString(p.Resume) {
		return nil, errors.New("fill in the exact resume UUID in the plan")
	}
	args = append(args, takt, "agent", "--name", p.Program, "--", p.Program)
	if p.Program == "claude" {
		return append(args, "--resume", p.Resume), nil
	}
	// The existing shared Codex server may still own this thread.
	return append(args, "resume", p.Resume), nil
}

func (p Plan) Preview(w io.Writer) {
	for _, item := range p.Panes {
		fmt.Fprintf(w, "%s  %s  %s  %s", item.ID, item.Name, item.Program, item.Dir)
		if _, err := item.args("takt", p.Session); err != nil {
			fmt.Fprintf(w, " (%v)", err)
		}
		fmt.Fprintln(w)
	}
}

func (p Plan) Save(path string) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	enc := json.NewEncoder(f)
	enc.SetIndent("", "  ")
	err = enc.Encode(p)
	return errors.Join(err, f.Close())
}

func Load(path string) (Plan, error) {
	var p Plan
	data, err := os.ReadFile(path)
	if err != nil {
		return p, err
	}
	if err := json.Unmarshal(data, &p); err != nil {
		return p, err
	}
	if len(p.Panes) == 0 {
		return p, errors.New("no panes in this migration plan")
	}
	return p, nil
}

// Apply leaves the TUI in the user's control. Re-read the live inventory
// before starting anything and reject an agent still in its source pane.
func (p Plan) Apply(ctx context.Context, takt string, w io.Writer) error {
	var r struct{ Snapshot snapshot }
	if err := tui(ctx, p.Session, &r, "api", "snapshot"); err != nil {
		return err
	}
	live := map[string]bool{}
	occupied := map[string]bool{}
	for _, pane := range r.Snapshot.Panes {
		live[pane.ID] = true
		occupied[pane.ID] = pane.Agent != ""
	}
	var errs []error
	for _, item := range p.Panes {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		busy := occupied[item.ID] || (live[item.ID] && foregroundShell(ctx, p.Session, item.ID) == "")
		err := item.start(ctx, takt, p.Session, busy, w)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s (%s): %w", item.Name, item.ID, err))
		}
	}
	return errors.Join(errs...)
}

func (p Pane) start(ctx context.Context, takt, session string, busy bool, w io.Writer) error {
	args, err := p.args(takt, session)
	if err != nil {
		return err
	}
	data, err := invoke(ctx, "ls", "--label", p.identity(session))
	if err != nil {
		return err
	}
	var list struct{ Terminals []struct{ Address string } }
	if err := json.Unmarshal(data, &list); err != nil || list.Terminals == nil {
		return errors.New("unexpected hc ls response")
	}
	for _, terminal := range list.Terminals {
		if !strings.Contains(terminal.Address, "/") {
			fmt.Fprintf(w, "%s already present at %s\n", p.ID, terminal.Address)
			return nil
		}
	}
	if busy {
		return errors.New("source pane still occupied, exit its program and retry")
	}
	if info, err := os.Stat(p.Dir); err != nil || !info.IsDir() {
		return fmt.Errorf("missing working directory %s", p.Dir)
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "hc", args...)
	cmd.WaitDelay = time.Second
	cmd.Stderr = w
	data, err = cmd.Output()
	if err != nil {
		return fmt.Errorf("hc run: %w", err)
	}
	var result struct{ Address string }
	if err := json.Unmarshal(data, &result); err != nil || result.Address == "" {
		return errors.New("check hc ls for the new terminal")
	}
	fmt.Fprintf(w, "%s started at %s, check with hc attach %s\n", p.Name, result.Address, result.Address)
	return nil
}
