package worker

import (
	"bytes"
	"os"
	"runtime"
	"strings"
	"testing"
)

// Run against an actual SDK installation. Exercise checkout, the platform's
// process supervisor and the helper protocol together.
func TestMXCShippedJob(t *testing.T) {
	if os.Getenv("TAKT_MXC") == "" {
		t.Skip("set TAKT_MXC to the adapter")
	}
	t.Setenv("TAKT_CACHE_DIR", t.TempDir())
	t.Setenv("TAKT_STATE_DIR", t.TempDir())
	req, remote := withJob(t)
	req.RemoteGitURL = remote
	req.Env = []string{"CHECK=forwarded"}
	req.MemMB, req.Cores, req.TimeoutSec = 1024, 1, 30
	req.Features = []string{"mxc"}
	req.PrepareCmd = "touch prepared"
	req.Command = `test -f prepared && git cat-file -e HEAD && cat "$TAKT_WITH_LIB/version" && echo "$CHECK"`
	switch runtime.GOOS {
	case "linux":
		req.Features = append(req.Features, "linux-sandbox")
	case "darwin":
		req.Features = append(req.Features, "macos-native")
		req.NativeMac = true
	case "windows":
		req.Features = append(req.Features, "windows-native")
		req.PrepareCmd = ""
		req.Command = `type "%TAKT_WITH_LIB%\version" && echo %CHECK%`
	default:
		t.Skip("unsupported OS")
	}
	var out bytes.Buffer
	res := RunExec(t.Context(), req, &out)
	if res.ExitCode != 0 || !strings.Contains(out.String(), "uncommitted") || !strings.Contains(out.String(), "forwarded") {
		t.Fatalf("%+v %s", res, out.String())
	}
}
