package main

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"takt.now/takt/internal/model"
)

func TestStatusSaysTheQueueIsDraining(t *testing.T) {
	st := model.StatusSummary{Draining: true, Running: []model.Job{{ID: "a", State: model.StateRunning}}}
	var b bytes.Buffer
	writeStatus(&b, st, model.Caller{}, time.Now(), false)
	if want := "Queue: 1 running, 0 waiting (draining: no new job starts until Takt restarts)"; !strings.Contains(b.String(), want) {
		t.Fatalf("status of a draining coordinator:\n%s\nwant %q", b.String(), want)
	}
	st.Draining = false
	b.Reset()
	writeStatus(&b, st, model.Caller{}, time.Now(), false)
	if strings.Contains(b.String(), "draining") {
		t.Fatalf("status says draining when it isn't:\n%s", b.String())
	}
}
