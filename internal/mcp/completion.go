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
	mu       sync.Mutex
	recent   []completion
	once     sync.Once
	listener context.CancelFunc
	ctx      context.Context
}

type completion struct {
	ID       string         `json:"job_id"`
	State    model.JobState `json:"state"`
	ExitCode int            `json:"exit_code"`
}

func (f *completionFeed) options(key string, watch func(*mcp.ServerSession, string)) *mcp.ServerOptions {
	check := func(uri string) error {
		if uri != completionURI {
			return fmt.Errorf("unknown resource %q", uri)
		}
		return nil
	}
	return &mcp.ServerOptions{
		SubscribeHandler: func(_ context.Context, r *mcp.SubscribeRequest) error {
			if err := check(r.Params.URI); err != nil {
				return err
			}
			f.start(r.Session)
			f.mu.Lock()
			defer f.mu.Unlock()
			if f.listener != nil {
				return nil
			}
			ctx, cancel := context.WithCancel(f.ctx)
			if err := listenDetached(ctx, key, func(id string) { watch(r.Session, id) }); err != nil {
				cancel()
				return err
			}
			f.listener = cancel
			return nil
		},
		UnsubscribeHandler: func(_ context.Context, r *mcp.UnsubscribeRequest) error {
			if err := check(r.Params.URI); err != nil {
				return err
			}
			f.mu.Lock()
			defer f.mu.Unlock()
			if f.listener != nil {
				f.listener()
				f.listener = nil
			}
			return nil
		},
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

func (f *completionFeed) start(session *mcp.ServerSession) {
	f.once.Do(func() {
		ctx, cancel := context.WithCancel(context.Background())
		f.ctx = ctx
		go func() { _ = session.Wait(); cancel() }()
	})
}

func (f *completionFeed) watch(srv *mcp.Server, session *mcp.ServerSession, client *coord.Client, id string) {
	f.start(session)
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
