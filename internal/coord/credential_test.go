package coord

import (
	"context"
	"errors"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"takt.now/takt/internal/link"
	"takt.now/takt/internal/model"
)

// A join token is used to join, not kept: the worker that connects with it
// is handed a credential of its own, and the join token stops working once
// that one is used. Until then it still works, so a worker that stopped
// before it stored the credential gets another.
func TestJoinTokenIsReplacedByACredential(t *testing.T) {
	ts := &tokenStore{path: filepath.Join(t.TempDir(), "tokens.json")}
	join, _ := ts.mintToken(joinToken{NotUsed: true, Coordinator: true})
	if got := ts.credential(join); got != "" {
		t.Fatal("a token nobody connected with got a credential")
	}
	if name, err := ts.auth(join, link.Hello{Machine: "tower"}); err != nil || name != "tower" {
		t.Fatal(name, err)
	}
	first := ts.credential(join)
	if first == "" || first == join {
		t.Fatal("no credential for the worker that joined")
	}

	// The worker stopped before it stored it: the join token connects
	// again and gets another, and the one never stored is gone.
	if _, err := ts.auth(join, link.Hello{Machine: "tower"}); err != nil {
		t.Fatalf("the join token stopped before its credential was used: %v", err)
	}
	second := ts.credential(join)
	if second == "" || second == first {
		t.Fatal("no new credential after the first was lost")
	}
	if ts.machineFor(first) != "" {
		t.Fatal("a credential the worker never stored still works")
	}

	// Used once, the credential is the machine's, with what the join
	// token said about it, and the join token is unknown: not revoked,
	// which would tell a worker to uninstall.
	if !ts.takeNotUsed("tower") || ts.takeNotUsed("tower") {
		t.Fatal("the machine's wish to run no jobs wasn't applied exactly once")
	}
	if ts.machineFor(second) != "tower" {
		t.Fatal("the credential doesn't name its machine")
	}
	if _, err := ts.auth(join, link.Hello{Machine: "tower"}); err == nil || errors.Is(err, link.ErrRevoked) || !strings.Contains(err.Error(), "unknown token") {
		t.Fatalf("the join token after its credential was used: %v", err)
	}
	if ts.machineFor(join) != "" {
		t.Fatal("the join token still names the machine")
	}
	if name, err := ts.auth(second, link.Hello{Machine: "tower"}); err != nil || name != "tower" {
		t.Fatal(name, err)
	}
	if got := ts.credential(second); got != "" {
		t.Fatal("a credential was replaced again")
	}
	if !ts.coordinatorMachine("tower") || ts.takeNotUsed("tower") {
		t.Fatal("the credential lost what the join token said about the machine")
	}
	if len(ts.load()) != 1 {
		t.Fatalf("tokens kept: %+v", ts.load())
	}

	// takt remove revokes it like any token.
	ts.revoke("tower")
	if _, err := ts.auth(second, link.Hello{Machine: "tower"}); !errors.Is(err, link.ErrRevoked) {
		t.Fatalf("after remove: %v", err)
	}

	// A job VM's one-job token is not replaced.
	vm, _ := ts.mintFor("vm-1", "job-1", "tower")
	if _, err := ts.auth(vm, link.Hello{Machine: "vm-1"}); err != nil {
		t.Fatal(err)
	}
	if got := ts.credential(vm); got != "" {
		t.Fatal("a job VM's token got a credential")
	}
}

// Over the link: the worker stores the credential it is handed, dials with
// it from then on, and the token from the join line no longer works, for
// the link or for the CLI. A worker from before this ignores the credential
// and keeps its join token.
func TestWorkerSwapsItsJoinTokenOverTheLink(t *testing.T) {
	c, err := New(Config{StateDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	port := serveLink(t, c)
	join, _ := c.tokens.mint()
	var mu sync.Mutex
	stored := ""
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	cfg := link.WorkerConfig{URL: "https://127.0.0.1:" + port, Token: join, Pin: c.linkPin, Name: "laptop"}
	cfg.OnCredential = func(tok string) error {
		mu.Lock()
		defer mu.Unlock()
		stored = tok
		return nil
	}
	hello := link.Hello{Machine: "laptop", Version: model.BuildVersion, OS: runtime.GOOS, Arch: runtime.GOARCH}
	go func() {
		_ = link.Serve(ctx, cfg, hello, link.Handler(testWorkerCalls("laptop")), func(string, ...any) {})
	}()
	waitFor(t, "laptop to connect", 30*time.Second, func() bool { return c.hub.Connected("laptop") })
	mu.Lock()
	cred := stored
	mu.Unlock()
	if cred == "" || cred == join {
		t.Fatal("the worker was handed no credential")
	}
	if c.tokens.machineFor(join) != "laptop" {
		t.Fatal("the join token stopped before the credential was used")
	}

	// A client made with the join token, as the installer's is, reads the
	// config again when the coordinator refuses it.
	cl := NewRemoteClient(link.WorkerConfig{URL: cfg.URL, Token: join, Pin: c.linkPin, Name: "laptop"})
	cl.reloadToken = func() string { return cred }
	if _, err := NewRemoteClient(link.WorkerConfig{URL: cfg.URL, Token: cred, Pin: c.linkPin, Name: "laptop"}).Machines(ctx); err != nil {
		t.Fatal(err)
	}
	if c.tokens.machineFor(join) != "" {
		t.Fatal("the join token works after its credential was used")
	}
	if _, err := cl.Machines(ctx); err != nil {
		t.Fatalf("a client holding the join token didn't move to the credential: %v", err)
	}
	stale := NewRemoteClient(link.WorkerConfig{URL: cfg.URL, Token: join, Pin: c.linkPin, Name: "laptop"})
	if _, err := stale.Machines(ctx); err == nil {
		t.Fatal("the join token still reaches the client API")
	}

	// The link drops: the worker dials again with the credential.
	c.hub.Drop("laptop")
	waitFor(t, "laptop to connect again", 30*time.Second, func() bool { return c.hub.Connected("laptop") })

	// An older worker takes no credential: its join token goes on working.
	old, _ := c.tokens.mint()
	joinWith(t, c, "oldbox", old)
	c.hub.Drop("oldbox")
	waitFor(t, "oldbox to connect again", 30*time.Second, func() bool { return c.hub.Connected("oldbox") })
	if c.tokens.machineFor(old) != "oldbox" {
		t.Fatal("an older worker lost its token")
	}
}
