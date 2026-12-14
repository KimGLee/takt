//go:build !windows

package worker

import (
	"context"
	"strings"
	"time"

	"takt.now/takt/internal/paths"
	"takt.now/takt/internal/sysinstall"
)

// removeTunnelKeyScript takes the coordinator's tunnel key line out of the
// authorized_keys of whoever runs it, in place, and prints "removed" when
// it was there.
const removeTunnelKeyScript = `f="$HOME/.ssh/authorized_keys"
[ -f "$f" ] || exit 0
grep -q '` + sysinstall.TunnelKeyComment + `[[:space:]]*$' "$f" || exit 0
umask 077
t=$(mktemp "$f.XXXXXX") || exit 1
grep -v '` + sysinstall.TunnelKeyComment + `[[:space:]]*$' "$f" >"$t"
cat "$t" >"$f" && echo removed
rm -f "$t"`

// removePeopleTunnelKeys takes the coordinator's tunnel key out of the
// authorized_keys of each of a system install's people, and returns whose
// it was in. takt join --tunnel adds the key for the login it reached the
// machine with, whose home Takt's account can't write: it asks as each of
// them, through the sudo rule --here jobs run by. A key added for root
// stays until sudo takt uninstall, which removes it.
func removePeopleTunnelKeys() (removed []string) {
	sys, ok := paths.SystemInstall()
	if !ok {
		return nil
	}
	return removeTunnelKeysOf(sys.Users)
}

func removeTunnelKeysOf(people []string) (removed []string) {
	for _, name := range people {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		out, err := runAsPerson(ctx, name, removeTunnelKeyScript)
		cancel()
		if err == nil && strings.TrimSpace(out) == "removed" {
			removed = append(removed, name)
		}
	}
	return removed
}
