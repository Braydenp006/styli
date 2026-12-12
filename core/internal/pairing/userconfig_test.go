package pairing_test

import (
	"os"
	"testing"
)

// TestMain gives the tests their own user config folder: an atrium started here names itself in the user's
// pointer note (pairing.FindLocal), which must never be the real one.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "styli-userconfig")
	if err != nil {
		panic(err)
	}
	for _, k := range []string{"XDG_CONFIG_HOME", "HOME", "AppData"} {
		os.Setenv(k, dir)
	}
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}
