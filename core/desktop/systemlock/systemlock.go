// Package systemlock tells the desktop app when this computer locks, for
// atrium lock's "lock when this computer locks" (an optional switch, off until
// set). Linux, through D-Bus: logind's Lock signal and LockedHint for this
// session, and the screensaver's ActiveChanged (freedesktop and GNOME).
// Windows and macOS ask every two seconds whether the session is locked
// (watchPolled).
package systemlock

import (
	"github.com/godbus/dbus/v5"
)

const (
	login1       = "org.freedesktop.login1"
	sessionIface = "org.freedesktop.login1.Session"
	propsIface   = "org.freedesktop.DBus.Properties"
)

// isLock says whether one D-Bus signal means the computer has locked.
// session is this login session's object path ("" if unknown).
func isLock(s *dbus.Signal, session dbus.ObjectPath) bool {
	switch s.Name {
	case sessionIface + ".Lock":
		return session == "" || s.Path == session
	case propsIface + ".PropertiesChanged":
		if s.Path != session || session == "" || len(s.Body) < 2 {
			return false
		}
		if iface, _ := s.Body[0].(string); iface != sessionIface {
			return false
		}
		changed, _ := s.Body[1].(map[string]dbus.Variant)
		v, ok := changed["LockedHint"]
		if !ok {
			return false
		}
		locked, _ := v.Value().(bool)
		return locked
	case "org.freedesktop.ScreenSaver.ActiveChanged", "org.gnome.ScreenSaver.ActiveChanged":
		if len(s.Body) < 1 {
			return false
		}
		active, _ := s.Body[0].(bool)
		return active
	}
	return false
}
