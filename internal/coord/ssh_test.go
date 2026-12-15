package coord

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"takt.now/takt/internal/link"
	"takt.now/takt/internal/model"
)

func TestFleetSSHRequiresAccessAndRevocationClosesTheStream(t *testing.T) {
	c, cfg := remoteFleet(t)
	if err := c.store.UpsertMachine(model.Machine{Name: cfg.Name}); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	t.Cleanup(cancel)

	calls := testWorkerCalls("workstation")
	calls["connect-ssh"] = func(_ context.Context, args []string, in io.Reader, out io.Writer) (any, error) {
		if len(args) != 0 {
			return nil, fmt.Errorf("worker received a destination from the client: %v", args)
		}
		if _, err := out.Write([]byte{0, 'S', 'S', 'H', '\n'}); err != nil {
			return nil, err
		}
		_, err := io.Copy(out, in)
		return nil, err
	}
	linkWorkerCalls(t, c, "workstation", true, calls)

	local := httptest.NewServer(c.routes())
	t.Cleanup(local.Close)
	admin := &Client{base: local.URL, http: local.Client()}
	client := NewRemoteClient(cfg)
	if err := client.ConnectSSH(ctx, "workstation", nil, io.Discard); err == nil || !strings.Contains(err.Error(), "not allowed") {
		t.Fatalf("default SSH denial: %v", err)
	}
	if err := client.SetSSHAccess(ctx, cfg.Name, "workstation", true); err == nil || !strings.Contains(err.Error(), "coordinator's machine only") {
		t.Fatalf("remote access edit: %v", err)
	}
	if err := admin.SetSSHAccess(ctx, cfg.Name, "workstation", true); err != nil {
		t.Fatal(err)
	}
	if got, err := admin.ListSSHAccess(ctx); err != nil || len(got) != 1 || got[0].Source != cfg.Name || got[0].Target != "workstation" {
		t.Fatalf("grants = %+v, %v", got, err)
	}
	if err := admin.ConnectSSH(ctx, cfg.Name, nil, io.Discard); err == nil || !strings.Contains(err.Error(), "not allowed") {
		t.Fatalf("reverse SSH connection: %v", err)
	}
	vm, err := c.tokens.mintFor("win-job-test", "job-1", cfg.Name)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.tokens.auth(vm, link.Hello{Machine: "win-job-test"}); err != nil {
		t.Fatal(err)
	}
	vmCfg := cfg
	vmCfg.Token = vm
	if err := NewRemoteClient(vmCfg).ConnectSSH(ctx, "workstation", nil, io.Discard); err == nil || !strings.Contains(err.Error(), "can't use Takt's client API") {
		t.Fatalf("job-scoped SSH connection: %v", err)
	}

	stdin, write := io.Pipe()
	read, stdout := io.Pipe()
	t.Cleanup(func() {
		_ = write.Close()
		_ = read.Close()
	})
	greeting := make(chan []byte, 1)
	payload := []byte{0, 0xff, 0xa0, 'x'}
	go func() {
		all := make([]byte, len("SSH\n")+len(payload))
		_, _ = io.ReadFull(read, all)
		greeting <- all
	}()
	done := make(chan error, 1)
	go func() {
		done <- client.ConnectSSH(ctx, "workstation", stdin, stdout)
		_ = stdout.Close()
	}()
	go func() { _, _ = write.Write(payload) }()
	select {
	case got := <-greeting:
		if !bytes.Equal(got, append([]byte("SSH\n"), payload...)) {
			t.Fatalf("SSH stream got %v", got)
		}
	case <-ctx.Done():
		t.Fatal("SSH stream did not pass traffic both ways")
	}
	if events, err := c.store.ListEvents(10); err != nil || len(events) != 1 || events[0].Kind != "ssh" || !strings.Contains(events[0].Text, "gpubox to workstation") {
		t.Fatalf("SSH audit events: %+v, %v", events, err)
	}
	if err := admin.SetSSHAccess(ctx, cfg.Name, "workstation", false); err != nil {
		t.Fatal(err)
	}
	select {
	case <-done:
	case <-ctx.Done():
		t.Fatal("revocation left the SSH stream open")
	}
	if err := client.ConnectSSH(ctx, "workstation", nil, io.Discard); err == nil || !strings.Contains(err.Error(), "not allowed") {
		t.Fatalf("SSH access after revocation: %v", err)
	}

	if err := admin.SetSSHAccess(ctx, cfg.Name, "workstation", true); err != nil {
		t.Fatal(err)
	}
	replacement, err := c.tokens.mintToken(joinToken{For: cfg.Name, Takeover: true})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.authorizeWorker(replacement, link.Hello{Machine: cfg.Name}); err != nil {
		t.Fatal(err)
	}
	if got, err := admin.ListSSHAccess(ctx); err != nil || len(got) != 0 {
		t.Fatalf("replacement inherited SSH grants: %+v, %v", got, err)
	}
}

func TestHerdrTargetsFollowRolesAndGrants(t *testing.T) {
	c, cfg := remoteFleet(t)
	ctx := t.Context()
	save := func(m model.Machine) {
		t.Helper()
		if err := c.store.UpsertMachine(m); err != nil {
			t.Fatal(err)
		}
	}
	save(model.Machine{Name: cfg.Name, PausedSince: time.Now()})
	save(model.Machine{Name: "desk", Coordinator: true})
	save(model.Machine{Name: "mini"})
	local := httptest.NewServer(c.routes())
	defer local.Close()
	admin := &Client{base: local.URL, http: local.Client()}
	client := NewRemoteClient(cfg)
	check := func(cl *Client, want ...string) {
		t.Helper()
		got, err := cl.HerdrTargets(ctx)
		if err != nil || len(got) != len(want) {
			t.Fatalf("targets %v, %v, want %v", got, err, want)
		}
		for _, name := range want {
			if online, ok := got[name]; !ok || online {
				t.Fatalf("expected offline %s in %v", name, got)
			}
		}
	}
	check(client)
	for _, pair := range [][2]string{{cfg.Name, "desk"}, {"desk", "mini"}, {"desk", cfg.Name}} {
		if err := admin.SetSSHAccess(ctx, pair[0], pair[1], true); err != nil {
			t.Fatal(err)
		}
	}
	check(admin, "mini")
	check(client, "desk")
	save(model.Machine{Name: cfg.Name})
	check(admin, "mini", cfg.Name)
	save(model.Machine{Name: "mini", PausedSince: time.Now()})
	check(admin, cfg.Name)
	if err := c.store.DeleteMachine(cfg.Name); err != nil {
		t.Fatal(err)
	}
	check(admin)
}
