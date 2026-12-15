//go:build linux

package coord

import (
	"context"
	"encoding/json"
	"io"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"takt.now/takt/internal/herdr"
	"takt.now/takt/internal/model"
	"takt.now/takt/internal/worker"
)

// Exercise two real Herdr Core instances over a private coordinator, with
// the worker ending at the same forced command an SSH key would select.
// No real machine grants, login keys or user Herdr sessions are involved.
func TestHerdrCoreReconnect(t *testing.T) {
	hc := os.Getenv("TAKT_TEST_HC")
	cli := os.Getenv("TAKT_TEST_CLI")
	if hc == "" {
		t.Skip("set TAKT_TEST_HC and TAKT_TEST_CLI to the hc and takt binaries")
	}
	if !filepath.IsAbs(hc) || !filepath.IsAbs(cli) {
		t.Fatal("set TAKT_TEST_HC and TAKT_TEST_CLI to absolute paths")
	}
	dir, err := os.MkdirTemp("", "hc-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Second)
	defer cancel()
	command := func(ctx context.Context, side string, args ...string) *exec.Cmd {
		home := filepath.Join(dir, side)
		cmd := exec.CommandContext(ctx, hc, args...)
		cmd.Dir = home
		cmd.Env = []string{"PATH=" + dir + "/client:/usr/bin:/bin", "TAKT_SYSTEM_MARKER=none", "SHELL=/bin/sh", "TERM=xterm", "HOME=" + home, "XDG_RUNTIME_DIR=" + home, "XDG_CONFIG_HOME=" + home + "/config", "XDG_STATE_HOME=" + home + "/state", "XDG_CACHE_HOME=" + home + "/cache", "XDG_DATA_HOME=" + home + "/data"}
		return cmd
	}
	for _, side := range []string{"client", "target"} {
		if err := os.Mkdir(filepath.Join(dir, side), 0700); err != nil {
			t.Fatal(err)
		}
		defer func() {
			c, stop := context.WithTimeout(context.Background(), 4*time.Second)
			defer stop()
			_ = command(c, side, "server", "stop").Run()
		}()
	}
	// Run a private sshd in inetd mode. The local ssh wrapper only picks
	// the fixture config. ProxyCommand still has to call takt connect.
	clientHome := filepath.Join(dir, "client")
	for _, key := range []string{"host", "identity"} {
		if err := exec.CommandContext(ctx, "ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-f", dir+"/"+key).Run(); err != nil {
			t.Fatal(err)
		}
	}
	write := func(name, data string) {
		if err := os.WriteFile(dir+"/"+name, []byte(data), 0700); err != nil {
			t.Fatal(err)
		}
	}
	pub := func(key string) string {
		b, err := os.ReadFile(dir + "/" + key + ".pub")
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	write("known", "workstation "+pub("identity"))
	write("authorized", `restrict,command="`+dir+`/forced" `+pub("identity"))
	target := command(ctx, "target", "connect")
	write("forced", "#!/bin/sh\ncd "+target.Dir+" && exec env -i "+strings.Join(target.Env, " ")+" "+clientHome+"/hc connect\n")
	write("sshd", "HostKey "+dir+"/host\nAuthorizedKeysFile "+dir+"/authorized\nPasswordAuthentication no\nKbdInteractiveAuthentication no\nStrictModes no\n")
	write("client/.profile", "export PATH="+clientHome+":/usr/bin:/bin\n")
	write("client/ssh", "#!/bin/sh\nexport TAKT_SYSTEM_MARKER=none XDG_CONFIG_HOME="+clientHome+"/config PATH="+clientHome+":/usr/bin:/bin\nexec /usr/bin/ssh -F /dev/null -i "+dir+"/identity -o UserKnownHostsFile="+dir+"/known -o GlobalKnownHostsFile=/dev/null \"$@\" 2>>"+dir+"/errors\n")
	if err := os.Symlink(cli, clientHome+"/takt"); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(hc, clientHome+"/hc"); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"DBUS_SESSION_BUS_ADDRESS", "HC_TERMINAL_ID", "HC_SOCKET", "SSH_AUTH_SOCK"} {
		t.Setenv(key, "")
	}
	for _, item := range command(ctx, "client").Env {
		k, v, _ := strings.Cut(item, "=")
		t.Setenv(k, v)
	}
	c, cfg := remoteFleet(t)
	if err := c.store.UpsertMachine(model.Machine{Name: cfg.Name}); err != nil {
		t.Fatal(err)
	}
	calls := testWorkerCalls("workstation")
	calls["connect-ssh"] = func(callCtx context.Context, _ []string, in io.Reader, out io.Writer) (any, error) {
		if _, err := out.Write([]byte{worker.SSHReady}); err != nil {
			return nil, err
		}
		cmd := exec.CommandContext(callCtx, "/usr/bin/sshd", "-i", "-e", "-f", dir+"/sshd")
		cmd.Stdin, cmd.Stdout = in, out
		cmd.WaitDelay = time.Second
		return nil, cmd.Run()
	}
	linkWorkerCalls(t, c, "workstation", true, calls)
	local := httptest.NewServer(c.routes())
	defer local.Close()
	admin := &Client{base: local.URL, http: local.Client()}
	if err := admin.SetSSHAccess(ctx, cfg.Name, "workstation", true); err != nil {
		t.Fatal(err)
	}
	client := NewRemoteClient(cfg)
	cfgData, err := json.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(clientHome+"/config/takt", 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(clientHome+"/config/takt/worker.json", cfgData, 0600); err != nil {
		t.Fatal(err)
	}
	syncCmd := func() *exec.Cmd {
		cmd := exec.CommandContext(ctx, cli, "herdr", "sync")
		cmd.Dir = clientHome
		cmd.Env = command(ctx, "client").Env
		return cmd
	}
	if out, err := syncCmd().CombinedOutput(); err == nil {
		t.Fatalf("registered a different host key: %s", out)
	}
	if log, _ := os.ReadFile(dir + "/errors"); !strings.Contains(string(log), "Host key verification failed") {
		t.Fatalf("expected host key rejection, got %s", log)
	}
	write("known", "workstation "+pub("host"))
	run := func(args ...string) string {
		cmd := command(ctx, "client", args...)
		cmd.WaitDelay = 2 * time.Second
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("hc %v: %v %s", args, err, out)
		}
		return string(out)
	}
	syncFleet := func() {
		targets, err := client.HerdrTargets(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if out, err := syncCmd().CombinedOutput(); err != nil {
			details, _ := os.ReadFile(dir + "/errors")
			t.Fatalf("sync: %v %s %s", err, out, details)
		}
		if err := herdr.Reconcile(ctx, targets, false); err != nil {
			t.Fatal(err)
		}
	}
	syncFleet()
	run("run", "--on", "workstation", "--bg", "--name", "continuity", "--", "sh", "-c", "echo connected; read line; echo result-$line; sleep 10")
	run("server", "stop")
	run("send", "workstation/continuity", "resumed")
	for {
		if strings.Contains(run("read", "workstation/continuity"), "result-resumed") {
			break
		}
		select {
		case <-ctx.Done():
			t.Fatal("session did not resume")
		case <-time.After(100 * time.Millisecond):
		}
	}
	run("kill", "workstation/continuity")
	if err := admin.SetSSHAccess(ctx, cfg.Name, "workstation", false); err != nil {
		t.Fatal(err)
	}
	syncFleet()
	if strings.Contains(run("machine", "ls", "--json"), "workstation") {
		t.Fatal("revoked entry still present")
	}
}
