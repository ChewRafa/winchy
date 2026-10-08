//go:build windows

// Package console manages the process console window.
package console

import (
	"os"

	"golang.org/x/sys/windows"
)

var (
	kernel32             = windows.NewLazySystemDLL("kernel32.dll")
	procAttachConsole    = kernel32.NewProc("AttachConsole")
	procGetConsoleWindow = kernel32.NewProc("GetConsoleWindow")
	user32               = windows.NewLazySystemDLL("user32.dll")
	procShowWindow       = user32.NewProc("ShowWindow")
)

const (
	attachParentProcess = 0xFFFFFFFF // ATTACH_PARENT_PROCESS
	swHide              = 0
)

// AttachForCLI attaches a windowsgui build to the parent terminal only when
// std handles were not inherited (e.g. launched without redirection).
// When launched from a terminal or with pipes/files, handles are already
// valid and must be preserved — overwriting them breaks capture/redirection.
// Must be called before any stdout/stderr output.
func AttachForCLI() {
	if h, err := windows.GetStdHandle(windows.STD_OUTPUT_HANDLE); err == nil && h != 0 && h != windows.InvalidHandle {
		return // already have stdout (terminal, pipe, or file) — nothing to do
	}
	r1, _, _ := procAttachConsole.Call(uintptr(attachParentProcess))
	if r1 == 0 {
		return
	}
	if h, err := windows.GetStdHandle(windows.STD_OUTPUT_HANDLE); err == nil && h != 0 && h != windows.InvalidHandle {
		os.Stdout = os.NewFile(uintptr(h), "/dev/stdout")
	}
	if h, err := windows.GetStdHandle(windows.STD_ERROR_HANDLE); err == nil && h != 0 && h != windows.InvalidHandle {
		os.Stderr = os.NewFile(uintptr(h), "/dev/stderr")
	}
	if h, err := windows.GetStdHandle(windows.STD_INPUT_HANDLE); err == nil && h != 0 && h != windows.InvalidHandle {
		os.Stdin = os.NewFile(uintptr(h), "/dev/stdin")
	}
}

// HideForTray hides any owned console window when running the tray app.
// No-op for windowsgui builds (no console exists); covers plain
// `go build` console-subsystem binaries launched from Explorer.
func HideForTray() {
	r1, _, _ := procGetConsoleWindow.Call()
	if r1 == 0 {
		return
	}
	procShowWindow.Call(r1, uintptr(swHide))
}
