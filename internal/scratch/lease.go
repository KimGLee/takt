package scratch

import (
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Lease records a local job beside the session marker. It survives the
// submitting process and coordinator restarts. Only touch managed folders.
func Lease(root, path, id string) error {
	if root == "" || path == "" || id == "" || filepath.Base(id) != id {
		return nil
	}
	rel, err := filepath.Rel(root, path)
	if err != nil || !filepath.IsLocal(rel) || rel == "." {
		return nil
	}
	name, _, _ := strings.Cut(rel, string(filepath.Separator))
	dir := filepath.Join(root, name)
	if st, err := os.Lstat(dir); err != nil || !st.IsDir() {
		return nil
	}
	if _, ok := read(dir); !ok {
		return nil
	}
	f, err := os.OpenFile(filepath.Join(dir, ".takt-job-"+id), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if os.IsExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	now := time.Now()
	return os.Chtimes(filepath.Join(dir, marker), now, now)
}

// ActiveJobs returns the entire queued and running set once per sweep.
// If the coordinator is down, preserve leased folders and retry later.
type ActiveJobs func() (map[string]bool, error)

func leaseReason(dir string, active ActiveJobs) string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "could not check scratch leases"
	}
	for _, entry := range entries {
		id, ok := strings.CutPrefix(entry.Name(), ".takt-job-")
		if !ok {
			continue
		}
		if active == nil {
			return "job lease needs verification"
		}
		jobs, err := active()
		if err != nil {
			return "coordinator unavailable, could not verify job lease"
		}
		if jobs[id] {
			return "in use by job " + id
		}
	}
	return ""
}

// LeaseReferences covers agents that pass scratch paths literally because
// their command shells do not inherit the session's temporary directory.
// Only look for the managed root and session name, never evaluate shell text.
func LeaseReferences(root, id string, values ...string) error {
	if root == "" {
		return nil
	}
	prefix := filepath.Clean(root) + string(filepath.Separator)
	for _, value := range values {
		for {
			_, rest, ok := strings.Cut(value, prefix)
			if !ok {
				break
			}
			value = rest
			n := 0
			for _, c := range rest {
				if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9') {
					break
				}
				n++
			}
			if n > 0 && n <= 12 {
				if err := Lease(root, filepath.Join(root, rest[:n]), id); err != nil {
					return err
				}
			}
		}
	}
	return nil
}
