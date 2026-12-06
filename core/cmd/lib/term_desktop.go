//go:build !android

package main

import (
	"os"
	"os/signal"
	"syscall"
)

// quitWhenAskedToEnd makes SIGTERM a quit like any other: the system sends it at a
// shutdown, and an installer to replace the app. The run then ends cleanly, with what a
// quit keeps kept, and the next start doesn't take it for a crash (crash.New).
func quitWhenAskedToEnd() {
	asked := make(chan os.Signal, 1)
	signal.Notify(asked, syscall.SIGTERM)
	go func() {
		<-asked
		quit()
	}()
}
