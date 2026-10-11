//go:build !windows

package services

func pidAlive(pid int, image string) bool {
	return false
}
