//go:build !windows

// Package console manages the process console window.
package console

// AttachForCLI is a no-op on non-Windows.
func AttachForCLI() {}

// HideForTray is a no-op on non-Windows.
func HideForTray() {}
