package worker

import (
	"context"
	"os/exec"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

// How long nobody has used this machine, for a machine whose person
// turned jobs off but left auto-sleep on: Takt sleeps it only once it is
// sure nobody is at it. Known on macOS only so far (the HID idle time, and
// no remote login open); nil elsewhere, and such a machine is left awake.
var inputIdle struct {
	sync.Mutex
	at  time.Time
	sec *int
}

const inputIdleEvery = 30 * time.Second

var hidIdleTime = regexp.MustCompile(`"HIDIdleTime"\s*=\s*(\d+)`)

func inputIdleSec() *int {
	if runtime.GOOS != "darwin" {
		return nil
	}
	inputIdle.Lock()
	defer inputIdle.Unlock()
	if time.Since(inputIdle.at) < inputIdleEvery {
		return inputIdle.sec
	}
	inputIdle.at = time.Now()
	inputIdle.sec = nil
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "ioreg", "-c", "IOHIDSystem", "-d", "4").Output()
	if err != nil {
		return nil
	}
	who, _ := exec.CommandContext(ctx, "who").Output()
	inputIdle.sec = parseInputIdle(string(out), string(who))
	return inputIdle.sec
}

// parseInputIdle reads ioreg's HIDIdleTime (nanoseconds since the last
// key or pointer event) and who's logins: someone logged in from another
// machine is using it, whatever its keyboard says.
func parseInputIdle(ioreg, who string) *int {
	m := hidIdleTime.FindStringSubmatch(ioreg)
	if m == nil {
		return nil
	}
	ns, err := strconv.ParseInt(m[1], 10, 64)
	if err != nil {
		return nil
	}
	sec := int(ns / 1e9)
	for _, line := range strings.Split(who, "\n") {
		if strings.Contains(line, "(") { // a remote login names where it comes from
			sec = 0
		}
	}
	return &sec
}
