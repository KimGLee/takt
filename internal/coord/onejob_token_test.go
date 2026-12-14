package coord

import (
	"net/http"
	"strings"
	"testing"

	"takt.now/takt/internal/link"
)

// A job VM's token is its worker's: it links up and reports events for the
// log, and reaches nothing else. The code a job runs in its VM can read
// that token, so it must not submit or cancel jobs, read the fleet, or
// reach the image registry with it, as a joined machine's token does.
func TestAJobVMsTokenReachesOnlyWhatItsWorkerNeeds(t *testing.T) {
	// No loops: they would end the VM of a job the store doesn't hold.
	c, err := New(Config{StateDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Close)
	base := "https://127.0.0.1:" + serveLink(t, c)
	machine, _ := c.tokens.mint()
	if _, err := c.tokens.auth(machine, link.Hello{Machine: "gpubox"}); err != nil {
		t.Fatal(err)
	}
	vm, err := c.tokens.mintFor("win-ab12cd34-r0", "job-1", "gpubox")
	if err != nil {
		t.Fatal(err)
	}
	client := &http.Client{Transport: link.PinnedTransport(c.linkPin)}
	call := func(tok, method, path, body string) int {
		t.Helper()
		req, _ := http.NewRequest(method, base+path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+tok)
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp.StatusCode
	}
	for _, x := range []struct{ method, path, body string }{
		{"GET", ClientPath + "/status", ""},
		{"GET", ClientPath + "/machines", ""},
		{"POST", ClientPath + "/jobs", `{"command":"echo hi"}`},
		{"POST", ClientPath + "/machines/gpubox/sleep", ""},
		{"POST", ClientPath + "/windows-image", `{"op":"ask","arch":"amd64"}`},
	} {
		if got := call(vm, x.method, x.path, x.body); got != http.StatusForbidden {
			t.Errorf("a job VM's token on %s %s: %d, want 403", x.method, x.path, got)
		}
		if got := call(machine, x.method, x.path, x.body); got == http.StatusForbidden || got == http.StatusUnauthorized {
			t.Errorf("a joined machine's token on %s %s: %d", x.method, x.path, got)
		}
	}
	if c.registry != nil {
		if got := call(vm, "GET", "/v2/", ""); got != http.StatusUnauthorized {
			t.Errorf("a job VM's token on the registry: %d, want 401", got)
		}
		if got := call(machine, "GET", "/v2/", ""); got != http.StatusOK {
			t.Errorf("a joined machine's token on the registry: %d", got)
		}
	}
	// Its worker's events still land, under the machine that runs the VM.
	if got := call(vm, "POST", "/worker/event", `{"kind":"disk","text":"the VM's disk is nearly full"}`); got != http.StatusOK {
		t.Fatalf("a job VM's event: %d", got)
	}
	evs, _ := c.store.ListEvents(10)
	if len(evs) != 1 || evs[0].Machine != "gpubox" {
		t.Fatalf("events %+v", evs)
	}
	// And its worker still links up.
	if name, err := c.tokens.auth(vm, link.Hello{Machine: "win-ab12cd34-r0"}); err != nil || name != "win-ab12cd34-r0" {
		t.Fatalf("the VM's worker: %q %v", name, err)
	}
}
