//go:build !windows

package recorder

import (
	"os"
	"os/exec"
	"sync/atomic"
)

type cmdHandle struct {
	*exec.Cmd
	stopped atomic.Bool
}

func (c *cmdHandle) stop() {
	c.stopped.Store(true)
	if c.Process != nil {
		c.Process.Signal(os.Interrupt)
	}
}

func (c *cmdHandle) kill() {
	c.stopped.Store(true)
	if c.Process != nil {
		c.Process.Kill()
	}
}
