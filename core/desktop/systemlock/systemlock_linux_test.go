package systemlock

import (
	"context"
	"testing"
	"time"

	"github.com/godbus/dbus/v5"
)

// Quitting ends the watch on both buses. They once shared a channel, which each closed: a crash at every quit.
func TestWatchEndsOnBothBuses(t *testing.T) {
	for _, connect := range []func(...dbus.ConnOption) (*dbus.Conn, error){dbus.ConnectSystemBus, dbus.ConnectSessionBus} {
		c, err := connect()
		if err != nil {
			t.Skip("needs a system and a session bus: ", err)
		}
		c.Close()
	}
	ctx, cancel := context.WithCancel(context.Background())
	if err := Watch(ctx, func() {}); err != nil {
		t.Fatal(err)
	}
	cancel()
	time.Sleep(200 * time.Millisecond) // a second close would panic here
}
