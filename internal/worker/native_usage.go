package worker

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// nativeAttempts lists the detached runners for native jobs. VMs and
// containers keep their own accounting. The OS sampler verifies each live
// attempt before it uses the job's id.
func nativeAttempts(include func(ExecRequest) bool) (map[string]ExecRequest, bool) {
	root := filepath.Dir(JobRuntimeDir("job", 0))
	dirs, err := os.ReadDir(root)
	if os.IsNotExist(err) {
		return nil, true
	}
	if err != nil {
		return nil, false
	}
	attempts := map[string]ExecRequest{}
	for _, entry := range dirs {
		if !entry.IsDir() {
			continue
		}
		dir := filepath.Join(root, entry.Name())
		if !fileExists(filepath.Join(dir, "pid")) || fileExists(filepath.Join(dir, "result.json")) {
			continue
		}
		var req ExecRequest
		if readNativeRequest(dir, &req) != nil || req.JobID == "" || entry.Name() != AttemptKey(req.JobID, req.Attempt) || !include(req) {
			continue
		}
		attempts[dir] = req
	}
	return attempts, true
}

func readNativeRequest(dir string, req *ExecRequest) error {
	raw, err := os.ReadFile(filepath.Join(dir, "req.json"))
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, req)
}
