package mcpserver

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"takt.now/takt/internal/coord"
	"takt.now/takt/internal/model"
)

const completionURI = "takt://jobs/completions"

// One server serves one stdio agent. Keep a bounded, non-destructive
// history so coalesced notifications and fast jobs cannot race a read.
// Only wait delivers artifacts. The coordinator owns the durable result.
type completionFeed struct {
	mu     sync.Mutex
	recent []completion
	once   sync.Once
	ctx    context.Context
}

type completion struct {
	ID       string         `json:"job_id"`
	State    model.JobState `json:"state"`
	ExitCode int            `json:"exit_code"`
}

func completionOptions() *mcp.ServerOptions {
	check := func(uri string) error {
		if uri != completionURI {
			return fmt.Errorf("unknown resource %q", uri)
		}
		return nil
	}
	return &mcp.ServerOptions{
		SubscribeHandler:   func(_ context.Context, r *mcp.SubscribeRequest) error { return check(r.Params.URI) },
		UnsubscribeHandler: func(_ context.Context, r *mcp.UnsubscribeRequest) error { return check(r.Params.URI) },
	}
}

func (f *completionFeed) read(context.Context, *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
	f.mu.Lock()
	data, err := json.Marshal(f.recent)
	f.mu.Unlock()
	if err != nil {
		return nil, err
	}
	return &mcp.ReadResourceResult{Contents: []*mcp.ResourceContents{{URI: completionURI, MIMEType: "application/json", Text: string(data)}}}, nil
}

func (f *completionFeed) watch(srv *mcp.Server, session *mcp.ServerSession, client *coord.Client, id string) {
	f.once.Do(func() {
		ctx, cancel := context.WithCancel(context.Background())
		f.ctx = ctx
		go func() { _ = session.Wait(); cancel() }()
	})
	go func() {
		j, err := client.Wait(f.ctx, id)
		if err != nil {
			return
		}
		f.mu.Lock()
		if len(f.recent) == 64 {
			f.recent = f.recent[1:]
		}
		f.recent = append(f.recent, completion{j.ID, j.State, j.ExitCode})
		f.mu.Unlock()
		_ = srv.ResourceUpdated(f.ctx, &mcp.ResourceUpdatedNotificationParams{URI: completionURI})
	}()
}
