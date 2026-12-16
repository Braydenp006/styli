package main

import (
	"errors"
	"path/filepath"
	"strings"
)

const serviceName = "Styli"

const serviceDisplay = "Styli atrium"

// serviceArgs turns the options given to `styli service install` into the
// arguments the Windows service runs serve with. The settings and index folders
// default next to the service's own log in ProgramData, because a service does
// not get a user's profile folders; options given on the command line win.
func serviceArgs(programData string, args []string) ([]string, error) {
	var hasVault, hasConfig, hasData bool
	for _, a := range args {
		name := a
		if i := strings.IndexByte(name, '='); i >= 0 {
			name = name[:i]
		}
		switch name {
		case "--vault":
			hasVault = true
		case "--config":
			hasConfig = true
		case "--data":
			hasData = true
		}
	}
	if !hasVault {
		return nil, errors.New("service install: --vault is required")
	}
	out := []string{"serve"}
	if !hasConfig {
		out = append(out, "--config", filepath.Join(programData, "Styli", "config"))
	}
	if !hasData {
		out = append(out, "--data", filepath.Join(programData, "Styli", "data"))
	}
	return append(out, args...), nil
}

// serviceLogPath is where the service sends everything serve prints; a service
// has no terminal, and this is the only place to look when it does not start.
func serviceLogPath(programData string) string {
	return filepath.Join(programData, "Styli", "styli.log")
}
