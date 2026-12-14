package scratch

import "time"

// processAlive: not known on Windows, where a folder goes by when its
// session last ran a command.
func processAlive(int, time.Time) bool { return false }
