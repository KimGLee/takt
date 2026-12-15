package mcpserver

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"takt.now/takt/internal/model"
)

func TestCompletionSubscription(t *testing.T) {
	updates := make(chan string, 2)
	cs, c := agentSessionWith(t, &mcp.ClientOptions{ResourceUpdatedHandler: func(_ context.Context, r *mcp.ResourceUpdatedNotificationRequest) { updates <- r.Params.URI }})
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := cs.Subscribe(ctx, &mcp.SubscribeParams{URI: completionURI}); err != nil {
		t.Fatal(err)
	}
	text, bad := callText(t, cs, "run", map[string]any{"command": "true", "features": []string{"cuda"}})
	var r struct {
		ID string `json:"job_id"`
	}
	if bad || json.Unmarshal([]byte(text), &r) != nil || r.ID == "" {
		t.Fatal(text)
	}
	if err := c.Cancel(r.ID, "test"); err != nil {
		t.Fatal(err)
	}
	select {
	case uri := <-updates:
		if uri != completionURI {
			t.Fatal(uri)
		}
	case <-ctx.Done():
		t.Fatal("no completion update")
	}
	result, err := cs.ReadResource(ctx, &mcp.ReadResourceParams{URI: completionURI})
	if err != nil {
		t.Fatal(err)
	}
	var events []completion
	if err := json.Unmarshal([]byte(result.Contents[0].Text), &events); err != nil || len(events) != 1 || events[0].ID != r.ID || events[0].State != model.StateCancelled {
		t.Fatalf("%v %v", events, err)
	}
	if err := cs.Unsubscribe(ctx, &mcp.UnsubscribeParams{URI: completionURI}); err != nil {
		t.Fatal(err)
	}
}

func TestDetachedCLICompletionIsScopedToSubscriber(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	t.Setenv("TAKT_SESSION", "first")
	updates := make(chan string, 4)
	cs, c := agentSessionWith(t, &mcp.ClientOptions{ResourceUpdatedHandler: func(_ context.Context, r *mcp.ResourceUpdatedNotificationRequest) { updates <- r.Params.URI }})
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	if err := cs.Subscribe(ctx, &mcp.SubscribeParams{URI: completionURI}); err != nil {
		t.Fatal(err)
	}
	var want string
	for _, key := range []string{"second", "first"} {
		j, err := c.Submit(model.Job{Command: "true", Needs: model.Needs{Features: []string{"cuda"}}})
		if err != nil {
			t.Fatal(err)
		}
		if err := c.Cancel(j.ID, "test"); err != nil {
			t.Fatal(err)
		}
		NotifyDetached(key, j.ID)
		want = j.ID
	}
	select {
	case <-updates:
	case <-ctx.Done():
		t.Fatal("missing CLI completion")
	}
	result, err := cs.ReadResource(ctx, &mcp.ReadResourceParams{URI: completionURI})
	if err != nil {
		t.Fatal(err)
	}
	var events []completion
	if err := json.Unmarshal([]byte(result.Contents[0].Text), &events); err != nil || len(events) != 1 || events[0].ID != want {
		t.Fatalf("%v %v", events, err)
	}
}
