//go:build !windows

// Package hide builds exec.Cmd values that never show a console window.
package hide

import "os/exec"

// Command is plain exec.Command on non-Windows (no console window concept).
func Command(name string, args ...string) *exec.Cmd {
	return exec.Command(name, args...)
}

// CommandGUI matches the Windows helper: GUI apps spawn normally.
func CommandGUI(name string, args ...string) *exec.Cmd {
	return exec.Command(name, args...)
}
