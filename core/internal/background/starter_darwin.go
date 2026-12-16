package background

import (
	"os"
	"path/filepath"
)

// systemStarter is a LaunchAgent in ~/Library/LaunchAgents, which launchd
// starts when the person signs in.
func systemStarter(exe, vault string) starter {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil
	}
	return &Autostart{Dir: filepath.Join(home, "Library", "LaunchAgents"), Exe: exe, Vault: vault, Mac: true}
}
