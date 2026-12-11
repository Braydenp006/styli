package systemlock

import (
	"testing"

	"github.com/godbus/dbus/v5"
)

func TestWhichSignalsMeanTheComputerLocked(t *testing.T) {
	const me = dbus.ObjectPath("/org/freedesktop/login1/session/_32")
	const other = dbus.ObjectPath("/org/freedesktop/login1/session/_37")
	props := func(path dbus.ObjectPath, iface string, hint any) *dbus.Signal {
		return &dbus.Signal{Path: path, Name: propsIface + ".PropertiesChanged",
			Body: []any{iface, map[string]dbus.Variant{"LockedHint": dbus.MakeVariant(hint)}, []string{}}}
	}
	for _, c := range []struct {
		name    string
		s       *dbus.Signal
		session dbus.ObjectPath
		want    bool
	}{
		{"logind lock, this session", &dbus.Signal{Path: me, Name: sessionIface + ".Lock"}, me, true},
		{"logind lock, another session", &dbus.Signal{Path: other, Name: sessionIface + ".Lock"}, me, false},
		{"logind lock, session unknown", &dbus.Signal{Path: other, Name: sessionIface + ".Lock"}, "", true},
		{"logind unlock", &dbus.Signal{Path: me, Name: sessionIface + ".Unlock"}, me, false},
		{"locked hint on", props(me, sessionIface, true), me, true},
		{"locked hint off", props(me, sessionIface, false), me, false},
		{"locked hint, another session", props(other, sessionIface, true), me, false},
		{"another interface's properties", props(me, "org.example.Other", true), me, false},
		{"screensaver on", &dbus.Signal{Name: "org.freedesktop.ScreenSaver.ActiveChanged", Body: []any{true}}, me, true},
		{"gnome screensaver on", &dbus.Signal{Name: "org.gnome.ScreenSaver.ActiveChanged", Body: []any{true}}, me, true},
		{"screensaver off", &dbus.Signal{Name: "org.gnome.ScreenSaver.ActiveChanged", Body: []any{false}}, me, false},
		{"screensaver, no body", &dbus.Signal{Name: "org.gnome.ScreenSaver.ActiveChanged"}, me, false},
		{"something else", &dbus.Signal{Name: "org.example.Lock"}, me, false},
	} {
		if got := isLock(c.s, c.session); got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}
