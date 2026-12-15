package scratch

import (
	"errors"
	"os"
	"path/filepath"
	"sort"
)

// Entry represents a managed folder, including those retained for a resume.
type Entry struct {
	Session
	Dir    string
	Active bool
}

// List reads only direct child directories with a matching session marker.
// Foreign files, links and half-written markers don't belong in the panel.
func List(root string) ([]Entry, error) {
	entries, err := os.ReadDir(root)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var result []Entry
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		path := filepath.Join(root, e.Name())
		session, ok := read(path)
		if !ok || Dir(root, session.ID) != path {
			continue
		}
		result = append(result, Entry{session, path, session.PID > 1 && alive(session.PID, session.Since)})
	}
	sort.SliceStable(result, func(i, j int) bool {
		a, b := result[i], result[j]
		if a.Active != b.Active {
			return a.Active
		}
		return a.Since.After(b.Since)
	})
	return result, nil
}
