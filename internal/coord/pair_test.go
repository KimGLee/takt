package coord

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"takt.now/takt/internal/link"
	"takt.now/takt/internal/model"
)

// A machine that asks to join gets no token until someone approves its
// code; the token goes out once, and the machine's wishes wait for it.
func TestPairingNeedsApproval(t *testing.T) {
	c, err := New(Config{StateDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	c.linkPin = "sha256//coordinatorkey="
	off := false
	mine, _ := PairNonce()
	r, err := c.askPair(PairRequest{Machine: "laptop", OS: "linux", RunJobs: false, AutoSleep: true, Interactive: &off, Commit: PairCommit(mine)}, "192.168.1.20")
	if err != nil {
		t.Fatal(err)
	}
	// Until the machine reveals its number there is no code, and nothing
	// to approve.
	if r.Code != "" || r.nonce == "" || len(c.PendingPairs()) != 0 {
		t.Fatalf("before the reveal: %+v, pending %+v", r, c.PendingPairs())
	}
	if r, err = c.revealPair(r.ID, mine); err != nil {
		t.Fatal(err)
	}
	if r.Code != PairCode(c.linkPin, r.nonce, mine) || PairCode("sha256//anotherkey=", r.nonce, mine) == r.Code {
		t.Fatalf("code %s isn't the key's and both numbers'", r.Code)
	}
	if _, err := c.revealPair(r.ID, mine); err == nil {
		t.Fatal("a request was revealed twice")
	}
	if a := c.pollPair(r.ID); a.State != "pending" || a.Token != "" {
		t.Fatalf("before approval: %+v", a)
	}
	if got := c.PendingPairs(); len(got) != 1 || got[0].Machine != "laptop" {
		t.Fatalf("pending %+v", got)
	}
	if _, err := c.DecidePair("ZZZ-ZZZ", true); err == nil {
		t.Fatal("approved a code nobody asked with")
	}
	if _, err := c.DecidePair(strings.ToLower(strings.ReplaceAll(r.Code, "-", "")), true); err != nil {
		t.Fatal(err)
	}
	a := c.pollPair(r.ID)
	if a.State != "approved" || a.Token == "" {
		t.Fatalf("after approval: %+v", a)
	}
	if again := c.pollPair(r.ID); again.Token != "" {
		t.Fatal("the token went out twice")
	}
	if name, err := c.tokens.auth(a.Token, link.Hello{Machine: "laptop"}); err != nil || name != "laptop" {
		t.Fatalf("the token doesn't join laptop: %q %v", name, err)
	}
	if m, ok, _ := c.store.GetMachine("laptop"); !ok || !m.AutoSleep || m.Interactive == nil || *m.Interactive {
		t.Fatalf("its wishes: %+v", m)
	}

	// Denied, and names that can't join.
	// An installer from before the commitment still gets a code at once.
	d, _ := c.askPair(PairRequest{Machine: "stranger"}, "10.0.0.9")
	if d.Code == "" || d.Code != oldPairCode(c.linkPin, d.ID) {
		t.Fatalf("an older installer's code: %+v", d)
	}
	if _, err := c.DecidePair(d.Code, false); err != nil {
		t.Fatal(err)
	}
	if a := c.pollPair(d.ID); a.State != "denied" || a.Token != "" {
		t.Fatalf("denied: %+v", a)
	}
	_ = c.store.UpsertMachine(model.Machine{Name: "tower"})
	for _, n := range []string{"tower", "Bad Name", "local"} {
		if _, err := c.askPair(PairRequest{Machine: n}, "x"); err == nil {
			t.Errorf("%q could ask to join", n)
		}
	}
}

// The machine's number must be the one it committed to, a request never
// revealed goes within the minute, and only so many wait at once: what
// keeps a machine in the middle to a few blind guesses at the code.
func TestPairingRevealIsBound(t *testing.T) {
	c, err := New(Config{StateDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	c.linkPin = "sha256//coordinatorkey="
	mine, _ := PairNonce()
	other, _ := PairNonce()
	r, err := c.askPair(PairRequest{Machine: "laptop", Commit: PairCommit(mine)}, "x")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.revealPair(r.ID, other); err == nil {
		t.Fatal("took a number the request wasn't made with")
	}
	if _, err := c.revealPair(r.ID, mine); err == nil {
		t.Fatal("a wrong number didn't end the request")
	}
	if _, err := c.askPair(PairRequest{Machine: "laptop", Commit: "abc"}, "x"); err == nil {
		t.Fatal("took a commitment that is no hash")
	}
	for i := 0; i < maxPending; i++ {
		if _, err := c.askPair(PairRequest{Machine: "laptop", Commit: PairCommit(other)}, "x"); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := c.askPair(PairRequest{Machine: "laptop", Commit: PairCommit(other)}, "x"); err == nil {
		t.Fatalf("more than %d unrevealed requests at once", maxPending)
	}
	if len(c.PendingPairs()) != 0 {
		t.Fatal("unrevealed requests show as waiting for approval")
	}
	old := pairRevealWait
	pairRevealWait = 0
	defer func() { pairRevealWait = old }()
	time.Sleep(time.Millisecond)
	if r, err = c.askPair(PairRequest{Machine: "laptop", Commit: PairCommit(mine)}, "x"); err != nil {
		t.Fatalf("unrevealed requests didn't expire: %v", err)
	}
	if _, err := c.revealPair(r.ID, mine); err == nil {
		t.Fatal("revealed after the time to reveal")
	}
}

// The installer and the coordinator show the same code. A machine in the
// middle, answering with its own key and passing everything on, makes the
// installer show another code than the coordinator's, so approving by code
// can't let it in; and one that answers as coordinators did before, with a
// code of its own choosing, is refused.
func TestPairingCodeCantBeChosen(t *testing.T) {
	c, err := New(Config{StateDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	addr := "127.0.0.1:" + serveLink(t, c)
	ctx := context.Background()

	id, code, err := AskToJoin(ctx, addr, c.linkPin, "tower", PairRequest{Machine: "laptop"})
	if err != nil {
		t.Fatal(err)
	}
	pending := c.PendingPairs()
	if len(pending) != 1 || pending[0].ID != id || pending[0].Code != code {
		t.Fatalf("the installer shows %s, the coordinator %+v", code, pending)
	}
	if _, err := c.DecidePair(code, false); err != nil {
		t.Fatal(err)
	}

	// In the middle: every request passed on to the real coordinator, and
	// its answers passed back, under the impostor's own key.
	relay := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		req, _ := http.NewRequest(r.Method, "https://"+addr+r.URL.Path, r.Body)
		resp, err := (&http.Client{Transport: link.PinnedTransport(c.linkPin)}).Do(req)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		defer resp.Body.Close()
		w.WriteHeader(resp.StatusCode)
		_, _ = io.Copy(w, resp.Body)
	}))
	defer relay.Close()
	fake := link.PinOf(relay.Certificate())
	_, code, err = AskToJoin(ctx, strings.TrimPrefix(relay.URL, "https://"), fake, "tower", PairRequest{Machine: "desk"})
	if err == nil {
		// Passing the real coordinator's code back unchanged is caught too:
		// the installer works its own out from the key it sees.
		t.Fatalf("the installer took the code %s from a coordinator in the middle", code)
	}
	if pending = c.PendingPairs(); len(pending) != 1 || pending[0].Machine != "desk" {
		t.Fatalf("pending %+v", pending)
	}

	// As a coordinator from before: an id and a code, no number.
	chosen := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]string{"id": "00", "code": "AAA-AAA", "coordinator": "tower"}, nil)
	}))
	defer chosen.Close()
	_, _, err = AskToJoin(ctx, strings.TrimPrefix(chosen.URL, "https://"), link.PinOf(chosen.Certificate()), "tower", PairRequest{Machine: "desk"})
	if err == nil || !strings.Contains(err.Error(), "update Takt") {
		t.Fatalf("a code the coordinator chose alone: %v", err)
	}
}

// A join code carries what a worker needs, and nothing else reads as one.
func TestJoinCode(t *testing.T) {
	c, err := New(Config{StateDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	c.linkPin, c.linkPort = "sha256//k=", "7743"
	code, err := c.JoinCode(JoinOptions{})
	if err != nil || !strings.HasPrefix(code, "takt-join-") {
		t.Fatal(code, err)
	}
	cfg, err := ParseJoinCode(code)
	if err != nil || cfg.Pin != "sha256//k=" || cfg.Token == "" || cfg.URL == "" {
		t.Fatalf("%+v %v", cfg, err)
	}
	if _, err := ParseJoinCode("curl -fsSL x | sh"); err == nil {
		t.Fatal("a line read as a join code")
	}
}
