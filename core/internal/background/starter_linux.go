package background

// systemStarter is a desktop entry in ~/.config/autostart.
func systemStarter(exe, vault string) starter {
	dir, err := LinuxAutostartDir()
	if err != nil {
		return nil
	}
	return &Autostart{Dir: dir, Exe: exe, Vault: vault}
}
