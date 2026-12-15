package protect

import (
	"fmt"
	"strconv"
	"strings"
)

// systemd reads unsuffixed numbers as bytes and uses binary K, M, G and T.
func sessionBytes(totalMB int, s string) (uint64, error) {
	if s == "" {
		_, limit := DefaultSessionCaps(totalMB)
		if limit == 0 {
			return 0, fmt.Errorf("cannot read physical memory. Set --mem-max explicitly")
		}
		return uint64(limit) << 20, nil
	}
	number := strings.ToUpper(strings.TrimSpace(s))
	shift := 0
	if len(number) > 0 {
		if i := strings.IndexByte("KMGT", number[len(number)-1]); i >= 0 {
			shift = 10 * (i + 1)
			number = number[:len(number)-1]
		}
	}
	n, err := strconv.ParseUint(number, 10, 63-shift)
	if err != nil || n == 0 {
		return 0, fmt.Errorf("invalid --mem-max %q, use a positive size such as 8G", s)
	}
	return n << shift, nil
}
