package worker

import (
	"os"
	"strconv"
	"strings"
)

// cpuPressure is Linux's CPU pressure (PSI some avg10): the share of the
// last ten seconds in which work waited for a CPU. ok is false where the
// kernel doesn't say.
func cpuPressure() (pct float64, ok bool) {
	data, err := os.ReadFile("/proc/pressure/cpu")
	if err != nil {
		return 0, false
	}
	return parseCPUPressure(string(data))
}

func parseCPUPressure(s string) (float64, bool) {
	for _, line := range strings.Split(s, "\n") {
		if !strings.HasPrefix(line, "some ") {
			continue
		}
		for _, tok := range strings.Fields(line) {
			if v, found := strings.CutPrefix(tok, "avg10="); found {
				pct, err := strconv.ParseFloat(v, 64)
				return pct, err == nil
			}
		}
	}
	return 0, false
}
