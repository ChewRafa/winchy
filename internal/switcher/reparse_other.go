//go:build !windows

package switcher

import "errors"

func readReparsePoint(link string) (string, error) {
	return "", errors.New("junctions are only supported on windows")
}
