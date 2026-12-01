// Package proc starts child processes in their own process group, so a whole process tree
// can be killed at once, and detaches the daemon.
package proc

import (
	"errors"
	"os"
	"os/exec"
	"syscall"
	"time"
)

// Group is a started child process whose whole tree can be killed at once.
type Group struct {
	Cmd *exec.Cmd
}

// Start starts cmd as the root of a new process group.
func Start(cmd *exec.Cmd) (*Group, error) {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.Setpgid = true
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	return &Group{Cmd: cmd}, nil
}

// Kill terminates the process and all of its descendants.
func (g *Group) Kill() {
	if g.Cmd.Process == nil {
		return
	}
	// Negative pid signals the whole process group created by Setpgid.
	_ = syscall.Kill(-g.Cmd.Process.Pid, syscall.SIGKILL)
	_ = g.Cmd.Process.Kill()
}

// Stop waits up to grace for the process to exit on its own (callers typically close stdin first),
// then kills the tree.
func (g *Group) Stop(done <-chan struct{}, grace time.Duration) {
	select {
	case <-done:
	case <-time.After(grace):
	}
	g.Kill()
}

// StartDetached starts cmd so it outlives the current process and terminal (used by `agent-shift start`).
func StartDetached(cmd *exec.Cmd) (*os.Process, error) {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.Setsid = true
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	return cmd.Process, nil
}

// Alive reports whether a process with this pid exists.
func Alive(pid int) bool {
	err := syscall.Kill(pid, 0)
	return err == nil || errors.Is(err, syscall.EPERM)
}
