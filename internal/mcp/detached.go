package mcpserver

import (
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// A detached CLI exits before completion. Hand only its job ID to each
// subscribed stdio server in the same agent session. Do not match by
// repository: several agents can be working in one checkout.
func listenerDir(key string) (string, string) {
	cache, err := os.UserCacheDir()
	if err != nil || key == "" {
		return "", ""
	}
	return filepath.Join(cache, "takt", "listeners"), fmt.Sprintf("%x-", sha256.Sum256([]byte(key)))
}

var listenerName = regexp.MustCompile(`^[a-f0-9]{64}-[0-9]+$`)
var noticeID = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,128}$`)

// NotifyDetached is best effort. The coordinator keeps the result by ID.
func NotifyDetached(key, id string) {
	root, prefix := listenerDir(key)
	if root == "" || !noticeID.MatchString(id) {
		return
	}
	entries, _ := os.ReadDir(root)
	for _, e := range entries {
		if !e.IsDir() || !strings.HasPrefix(e.Name(), prefix) {
			continue
		}
		f, err := os.OpenFile(filepath.Join(root, e.Name(), id), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err == nil {
			f.Close()
		}
	}
}

func listenDetached(ctx context.Context, key string, watch func(string)) error {
	root, prefix := listenerDir(key)
	if root == "" {
		return nil
	}
	if err := os.MkdirAll(root, 0700); err != nil {
		return err
	}
	// Reap abandoned listeners after a crash. A live one refreshes hourly.
	entries, _ := os.ReadDir(root)
	for _, e := range entries {
		if st, err := e.Info(); err == nil && st.IsDir() && listenerName.MatchString(e.Name()) && time.Since(st.ModTime()) > 24*time.Hour {
			_ = os.RemoveAll(filepath.Join(root, e.Name()))
		}
	}
	dir, err := os.MkdirTemp(root, prefix)
	if err != nil {
		return err
	}
	go func() {
		defer os.RemoveAll(dir)
		ticker := time.NewTicker(500 * time.Millisecond)
		defer ticker.Stop()
		heartbeat := time.NewTicker(time.Hour)
		defer heartbeat.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case now := <-heartbeat.C:
				_ = os.Chtimes(dir, now, now)
			case <-ticker.C:
				files, _ := os.ReadDir(dir)
				for _, file := range files {
					id := file.Name()
					if noticeID.MatchString(id) && os.Remove(filepath.Join(dir, id)) == nil {
						watch(id)
					}
				}
			}
		}
	}()
	return nil
}
