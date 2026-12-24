package systemlock

import (
	"context"
	"errors"
	"os"

	"github.com/godbus/dbus/v5"
)

// Supported says this system can tell when the computer locks.
const Supported = true

// Watch calls onLock each time the computer locks, until ctx ends. It fails
// only if neither the system bus nor the session bus can be watched.
func Watch(ctx context.Context, onLock func()) error {
	var session dbus.ObjectPath
	watching := 0
	listen := func(c *dbus.Conn) {
		ch := make(chan *dbus.Signal, 16) // its own: closing a connection closes its channel, and a second close is a panic
		c.Signal(ch)
		go func() { <-ctx.Done(); c.Close() }()
		go func() {
			for s := range ch {
				if ctx.Err() == nil && isLock(s, session) {
					onLock()
				}
			}
		}()
	}
	if sys, err := dbus.ConnectSystemBus(); err == nil {
		session = sessionPath(sys)
		opts := []dbus.MatchOption{dbus.WithMatchInterface(sessionIface), dbus.WithMatchMember("Lock")}
		if session != "" {
			opts = append(opts, dbus.WithMatchObjectPath(session))
		}
		if sys.AddMatchSignal(opts...) == nil {
			watching++
		}
		if session != "" && sys.AddMatchSignal(dbus.WithMatchInterface(propsIface), dbus.WithMatchMember("PropertiesChanged"), dbus.WithMatchObjectPath(session)) == nil {
			watching++
		}
		listen(sys)
	}
	if ses, err := dbus.ConnectSessionBus(); err == nil {
		for _, iface := range []string{"org.freedesktop.ScreenSaver", "org.gnome.ScreenSaver"} {
			if ses.AddMatchSignal(dbus.WithMatchInterface(iface), dbus.WithMatchMember("ActiveChanged")) == nil {
				watching++
			}
		}
		listen(ses)
	}
	if watching == 0 {
		return errors.New("cannot watch D-Bus for the computer locking")
	}
	return nil
}

// sessionPath finds this program's login session, "" if logind has none for
// it (the Lock signal is then taken from any session of this seat's user).
func sessionPath(sys *dbus.Conn) dbus.ObjectPath {
	mgr := sys.Object(login1, "/org/freedesktop/login1")
	var p dbus.ObjectPath
	if mgr.Call(login1+".Manager.GetSessionByPID", 0, uint32(os.Getpid())).Store(&p) == nil {
		return p
	}
	for _, id := range []string{os.Getenv("XDG_SESSION_ID"), "auto"} {
		if id != "" && mgr.Call(login1+".Manager.GetSession", 0, id).Store(&p) == nil {
			return p
		}
	}
	return ""
}
