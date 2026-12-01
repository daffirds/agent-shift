package daemon

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/daffirds/agent-shift/internal/app"
	"github.com/daffirds/agent-shift/internal/proc"
)

// Start installs and loads the LaunchAgent, which starts the daemon now and at every login,
// and waits until it answers. started is false when it was already running.
func Start(ctx context.Context) (rt *Runtime, started bool, err error) {
	if c, err := Connect(); err == nil {
		return c.Runtime(), false, nil
	}
	if err := app.EnsureHome(); err != nil {
		return nil, false, err
	}
	exe, err := os.Executable()
	if err != nil {
		return nil, false, err
	}
	if err := install(exe, os.Getenv("PATH")); err != nil {
		return nil, false, err
	}
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		if c, err := Connect(); err == nil {
			return c.Runtime(), true, nil
		}
		select {
		case <-ctx.Done():
			return nil, false, ctx.Err()
		case <-time.After(250 * time.Millisecond):
		}
	}
	tail, _ := os.ReadFile(filepath.Join(app.LogsDir(), "launchd.log"))
	if len(tail) > 2000 {
		tail = tail[len(tail)-2000:]
	}
	return nil, false, fmt.Errorf("daemon did not come up; see %s\n%s", app.LogPath(), strings.TrimSpace(string(tail)))
}

// Stop unloads the LaunchAgent, so the daemon stops now and no longer starts at login, and
// waits for it to exit. stopped is false when it was not running.
func Stop(ctx context.Context) (stopped bool, err error) {
	rt, _ := ReadRuntime()
	installed := Installed()
	if err := uninstall(); err != nil {
		return false, err
	}
	if rt == nil {
		return installed, nil
	}
	deadline := time.Now().Add(70 * time.Second)
	for time.Now().Before(deadline) {
		if !proc.Alive(rt.PID) {
			return true, nil
		}
		select {
		case <-ctx.Done():
			return false, ctx.Err()
		case <-time.After(250 * time.Millisecond):
		}
	}
	return false, fmt.Errorf("daemon (pid %d) is still running; if you started it with `agent-shift run`, stop it with Ctrl+C", rt.PID)
}
