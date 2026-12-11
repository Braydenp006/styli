package syncdev

import (
	"context"
	"crypto/tls"
	"errors"
	"io"
	"net/http"

	"styli/core/internal/handover"
	"styli/core/internal/recovery"
)

// ErrMoving means the atrium is moving to another machine (see handover): it
// takes no changes until it has, so this device keeps its own and waits. The
// pass is not an error worth backing off from: it is tried again every Retry.
var ErrMoving = errors.New("the atrium is moving to another machine; changes made here wait until it has")

// HandoverFunc checks the statement with which the atrium this device follows
// signed itself over to another machine, saves the new atrium, and returns how
// to reach it. An error means the statement is not believed: nothing changes.
type HandoverFunc func(st recovery.Statement) (tc *tls.Config, addr string, addrs []string, err error)

// SetCanHost says this device can be an atrium (desktop and command line), so
// the atrium offers it as a machine to move to. Call it before Run.
func (e *Engine) SetCanHost() {
	e.c.mu.Lock()
	e.c.canHost = true
	e.c.mu.Unlock()
}

// Request sends a request to the atrium, for the handover copy. A refusal is
// an error with an ErrCode method.
func (e *Engine) Request(ctx context.Context, method, path string, body io.Reader, size int64) (*http.Response, error) {
	return e.client().do(ctx, method, path, body, size)
}

// ErrCode is the atrium's error code.
func (e *apiError) ErrCode() string { return e.Code }

// follow swaps the client for one that talks to another atrium. The caller
// holds passMu.
func (e *Engine) follow(tc *tls.Config, addr string, addrs []string) {
	c := newClient(tc, addr)
	c.fallback(addrs...)
	e.c.mu.Lock()
	c.protocol, c.find, c.worked, c.canHost = e.c.protocol, e.c.find, e.c.worked, e.c.canHost
	e.c.mu.Unlock()
	e.mu.Lock()
	e.c = c // under both passMu and mu: see client()
	e.status.Atrium = addr
	e.mu.Unlock()
}

// handover acts on what the atrium's hello says about a move. It returns
// followed true when this pass now talks to the new atrium and should start
// again there.
func (e *Engine) handover(h *handover.Info, p *pass) (followed bool, err error) {
	e.mu.Lock()
	if h == nil {
		e.status.Handover = nil
	} else {
		i := *h
		i.Statement = nil
		e.status.Handover = &i
	}
	e.mu.Unlock()
	if h == nil {
		return false, nil
	}
	mine := e.ID != "" && h.To == e.ID
	switch h.Phase {
	case handover.Moving:
		if mine {
			return false, nil // this machine may still send its own changes, then copies
		}
		return false, ErrMoving
	case handover.Copying:
		return false, ErrMoving
	case handover.Moved:
		if mine || p.followed || h.Statement == nil || e.OnHandover == nil {
			return false, ErrMoving // this machine is about to start as the atrium
		}
		tc, addr, addrs, err := e.OnHandover(*h.Statement)
		if err != nil {
			e.logf("sync: the atrium says it moved, but its statement was not accepted: %v", err)
			return false, ErrMoving
		}
		e.follow(tc, addr, addrs)
		p.followed = true
		e.logf("sync: the atrium moved to another machine; following it at %s", addr)
		return true, nil
	}
	return false, nil
}
