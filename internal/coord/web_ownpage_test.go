package coord

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestTheDashboardRefusesAnotherSitesNameFromThisMachine(t *testing.T) {
	h := ownPage(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) }))
	for _, c := range []struct {
		what, remote, host, origin string
		want                       int
	}{
		{"its own page", "127.0.0.1:5000", "127.0.0.1:7742", "http://127.0.0.1:7742", 200},
		{"localhost", "[::1]:5000", "localhost:7742", "", 200},
		{"a rebinding page", "127.0.0.1:5000", "evil.example:7742", "", 403},
		{"another site's script", "127.0.0.1:5000", "127.0.0.1:7742", "https://evil.example", 403},
		{"a shared dashboard read from another machine", "192.168.1.20:5000", "tower.local:7742", "", 200},
	} {
		r := httptest.NewRequest("GET", "/api/status", nil)
		r.RemoteAddr, r.Host = c.remote, c.host
		if c.origin != "" {
			r.Header.Set("Origin", c.origin)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != c.want {
			t.Errorf("%s: %d, want %d", c.what, w.Code, c.want)
		}
	}
}
