package server

import (
	"fmt"
	"os"
	"time"
)

// trace appends a line to a debug trace file when CROSSPLANE_PLUGIN_TRACE is
// set. Temporary e2e debugging aid.
func trace(format string, args ...any) {
	path := os.Getenv("CROSSPLANE_PLUGIN_TRACE")
	if path == "" {
		return
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	fmt.Fprintf(f, "%s pid=%d %s\n", time.Now().Format("15:04:05.000"), os.Getpid(), fmt.Sprintf(format, args...))
}
