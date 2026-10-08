//go:build windows

// Package hide builds exec.Cmd values that never show a console window.
package hide

import (
	"os/exec"
	"syscall"
)

// Command is exec.Command plus HideWindow + CREATE_NO_WINDOW on Windows,
// so console (cmd, powershell, tasklist, ...) helpers never flash.
// Do NOT use for GUI apps (notepad, explorer): HideWindow would hide them.
func Command(name string, args ...string) *exec.Cmd {
	cmd := exec.Command(name, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000} // CREATE_NO_WINDOW
	return cmd
}

// CommandGUI is plain exec.Command on Windows: no HideWindow flags, so GUI
// apps (notepad.exe) show their window normally.
func CommandGUI(name string, args ...string) *exec.Cmd {
	return exec.Command(name, args...)
}
