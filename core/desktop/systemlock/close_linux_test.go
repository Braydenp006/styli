package systemlock

import (
	"context"
	"os"
	"testing"
	"time"
)

// Quitting ends both watches, of the system bus and the session bus, which share a channel: closed twice, it crashed the app.
func TestStoppingBothWatches(t *testing.T) {
	bus := os.Getenv("DBUS_SESSION_BUS_ADDRESS")
	if bus == "" {
		t.Skip("no session bus")
	}
	t.Setenv("DBUS_SYSTEM_BUS_ADDRESS", bus)
	ctx, cancel := context.WithCancel(context.Background())
	if err := Watch(ctx, func() {}); err != nil {
		t.Fatal(err)
	}
	cancel()
	time.Sleep(200 * time.Millisecond) // the crash comes from a goroutine
}
