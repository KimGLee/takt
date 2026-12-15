//go:build !darwin

package protect

import "fmt"

func WatchSession([]string) { fmt.Println("session watcher is only used on macOS") }
