package link

import (
	"context"
	"crypto/tls"
	"errors"
	"net/http"
	"sync"
	"testing"
	"time"
)

// credHub serves a hub whose Auth is auth, and returns its address and pin.
func credHub(t *testing.T, hub *Hub) (string, string) {
	t.Helper()
	cert, pin, err := LoadOrCreateCert(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	ln, err := tls.Listen("tcp", "127.0.0.1:0", &tls.Config{Certificates: []tls.Certificate{cert}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	mux := http.NewServeMux()
	mux.Handle(ConnectPath, hub)
	go (&http.Server{Handler: mux}).Serve(ln)
	return "https://" + ln.Addr().String(), pin
}

// waitLinked waits until the hub holds name's link, which is a moment
// after it checked the worker's token.
func waitLinked(t *testing.T, hub *Hub, name string) {
	t.Helper()
	for i := 0; i < 2000; i++ {
		if hub.Connected(name) {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("%s never linked", name)
}

// The worker stores the credential the coordinator hands it, and dials with
// it from then on. One that can't store it keeps dialing with its token.
func TestWorkerDialsWithTheCredentialItWasHanded(t *testing.T) {
	var mu sync.Mutex
	var seen []string
	hub := &Hub{
		Auth: func(token string, h Hello) (string, error) {
			mu.Lock()
			defer mu.Unlock()
			seen = append(seen, token)
			return h.Machine, nil
		},
		Credential: func(token string) string {
			if token == "join" {
				return "mine"
			}
			return ""
		},
	}
	url, pin := credHub(t, hub)
	tokens := func() []string {
		mu.Lock()
		defer mu.Unlock()
		return append([]string(nil), seen...)
	}
	waitTokens := func(n int) []string {
		t.Helper()
		for i := 0; i < 2000; i++ {
			if got := tokens(); len(got) >= n {
				return got
			}
			time.Sleep(5 * time.Millisecond)
		}
		t.Fatalf("the worker dialed %d times, want %d", len(tokens()), n)
		return nil
	}

	ctx, cancel := context.WithCancel(context.Background())
	stored := make(chan string, 4)
	cfg := WorkerConfig{URL: url, Token: "join", Pin: pin, Name: "laptop"}
	cfg.OnCredential = func(tok string) error { stored <- tok; return nil }
	go func() { _ = Serve(ctx, cfg, Hello{Machine: "laptop"}, http.NotFoundHandler(), t.Logf) }()
	select {
	case tok := <-stored:
		if tok != "mine" {
			t.Fatalf("stored %q", tok)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the worker was handed no credential")
	}
	waitLinked(t, hub, "laptop")
	hub.Drop("laptop")
	if got := waitTokens(2); got[0] != "join" || got[1] != "mine" {
		t.Fatalf("the worker dialed with %v", got)
	}
	cancel()

	// It couldn't store it: the join token is what it still has.
	mu.Lock()
	seen = nil
	mu.Unlock()
	ctx, cancel = context.WithCancel(context.Background())
	defer cancel()
	cfg.Name = "desk"
	cfg.OnCredential = func(string) error { return errors.New("disk full") }
	go func() { _ = Serve(ctx, cfg, Hello{Machine: "desk"}, http.NotFoundHandler(), t.Logf) }()
	waitLinked(t, hub, "desk")
	hub.Drop("desk")
	if got := waitTokens(2); got[0] != "join" || got[1] != "join" {
		t.Fatalf("a worker that stored nothing dialed with %v", got)
	}
}

// A machine that joined again with a line the coordinator refuses goes
// back to the credential it had, shows it while it tries the new one, and
// doesn't take that credential's removal for its own.
func TestWorkerGoesBackToItsPreviousCredential(t *testing.T) {
	var mu sync.Mutex
	shown := ""
	removed := false
	hub := &Hub{Auth: func(token string, h Hello) (string, error) {
		mu.Lock()
		defer mu.Unlock()
		switch token {
		case "spent":
			shown = h.Previous
			return "", errors.New("unknown token")
		case "mine":
			if removed {
				return "", ErrRevoked
			}
			return h.Machine, nil
		}
		return "", errors.New("unknown token")
	}}
	url, pin := credHub(t, hub)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	kept := make(chan string, 4)
	cfg := WorkerConfig{URL: url, Token: "spent", Previous: "mine", Pin: pin, Name: "laptop"}
	cfg.OnCredential = func(tok string) error { kept <- tok; return nil }
	go func() { _ = Serve(ctx, cfg, Hello{Machine: "laptop"}, http.NotFoundHandler(), t.Logf) }()
	select {
	case tok := <-kept:
		if tok != "mine" {
			t.Fatalf("the config got %q back", tok)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the worker never went back to its credential")
	}
	mu.Lock()
	if shown != "mine" {
		t.Errorf("the coordinator was shown %q with the new token", shown)
	}
	removed = true
	mu.Unlock()
	cancel()

	// Removed from the fleet before, and the new line doesn't join: the
	// worker keeps trying its line, and never says it was removed now.
	ctx2, cancel2 := context.WithTimeout(context.Background(), 1500*time.Millisecond)
	defer cancel2()
	err := Serve(ctx2, cfg, Hello{Machine: "laptop"}, http.NotFoundHandler(), t.Logf)
	if errors.Is(err, ErrRevoked) {
		t.Fatal("a join that failed read as this machine being removed")
	}
}
