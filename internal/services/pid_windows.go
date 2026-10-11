//go:build windows

package services

import (
	"path/filepath"

	"golang.org/x/sys/windows"
)

// pidAlive reports whether pid is a live process. When image is set, the
// process image name must match, so a recycled PID is not treated as ours.
func pidAlive(pid int, image string) bool {
	if pid <= 0 {
		return false
	}
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		return false
	}
	defer windows.CloseHandle(h)
	if image == "" {
		return true
	}
	buf := make([]uint16, 32768)
	n := uint32(len(buf))
	if err := windows.QueryFullProcessImageName(h, 0, &buf[0], &n); err != nil {
		return false
	}
	if n > uint32(len(buf)) {
		n = uint32(len(buf))
	}
	got := windows.UTF16ToString(buf[:n])
	return imageMatches(filepath.Base(got), image)
}
