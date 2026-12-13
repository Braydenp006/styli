//go:build windows

package recorder

import (
	"os/exec"
	"sync/atomic"
)

type cmdHandle struct {
	*exec.Cmd
	stopped atomic.Bool
}

// Windows has no interrupt to send another program; capture there is phase 7 (WASAPI loopback).
func (c *cmdHandle) stop() { c.kill() }

func (c *cmdHandle) kill() {
	c.stopped.Store(true)
	if c.Process != nil {
		c.Process.Kill()
	}
}
