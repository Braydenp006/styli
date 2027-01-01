//go:build !windows

package pdftext

import "os/exec"

func hide(*exec.Cmd) {}
