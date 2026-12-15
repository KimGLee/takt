package worker

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestWorkerAcceptsOnlyTheCallProtocol(t *testing.T) {
	h := Handler("test")
	for path, want := range map[string]int{"/exec": http.StatusNotFound, "/call": http.StatusForbidden} {
		r := httptest.NewRequest(http.MethodPost, path, nil)
		r.Header.Set("X-Takt-Args", `["unknown"]`)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != want {
			t.Errorf("%s returned %d, want %d", path, w.Code, want)
		}
	}
}
