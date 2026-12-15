//go:build linux

package coord

import (
	"context"
	"io"
	"net"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"takt.now/takt/internal/model"
	"takt.now/takt/internal/worker"
)

// Exercise two real Herdr Core instances over a private coordinator, with
// the worker ending at the same forced command an SSH key would select.
// No real machine grants, login keys or user Herdr sessions are involved.
func TestHerdrCoreReconnect(t *testing.T) {
	hc := os.Getenv("TAKT_TEST_HC")
	if hc == "" {
		t.Skip("set TAKT_TEST_HC to an absolute hc path and install socat")
	}
	if !filepath.IsAbs(hc) {
		t.Fatal("use an absolute hc path")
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
		cmd.Env = []string{"PATH=/usr/bin:/bin", "SHELL=/bin/sh", "TERM=xterm", "HOME=" + home, "XDG_RUNTIME_DIR=" + home, "XDG_CONFIG_HOME=" + home + "/config", "XDG_STATE_HOME=" + home + "/state", "XDG_CACHE_HOME=" + home + "/cache", "XDG_DATA_HOME=" + home + "/data"}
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
	c, cfg := remoteFleet(t)
	if err := c.store.UpsertMachine(model.Machine{Name: cfg.Name}); err != nil {
		t.Fatal(err)
	}
	calls := testWorkerCalls("workstation")
	calls["connect-ssh"] = func(callCtx context.Context, _ []string, in io.Reader, out io.Writer) (any, error) {
		if _, err := out.Write([]byte{worker.SSHReady}); err != nil {
			return nil, err
		}
		cmd := command(callCtx, "target", "connect")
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
	socket := filepath.Join(dir, "relay")
	listener, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go func() { defer conn.Close(); _ = client.ConnectSSH(ctx, "workstation", conn, conn) }()
		}
	}()
	run := func(args ...string) string {
		cmd := command(ctx, "client", args...)
		cmd.WaitDelay = 2 * time.Second
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("hc %v: %v %s", args, err, out)
		}
		return string(out)
	}
	run("machine", "add", "--name", "testbox", "--via", "sh -c 'exec socat - UNIX-CONNECT:$HOME/../relay'")
	run("run", "--on", "testbox", "--bg", "--name", "continuity", "--", "sh", "-c", "echo connected; read line; echo result-$line; sleep 10")
	run("server", "stop")
	run("send", "testbox/continuity", "resumed")
	for {
		if strings.Contains(run("read", "testbox/continuity"), "result-resumed") {
			break
		}
		select {
		case <-ctx.Done():
			t.Fatal("session did not resume")
		case <-time.After(100 * time.Millisecond):
		}
	}
	run("kill", "testbox/continuity")
}
