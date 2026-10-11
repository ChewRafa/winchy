//go:build windows

package switcher

import (
	"encoding/binary"
	"errors"
	"path/filepath"

	"golang.org/x/sys/windows"
)

const symlinkFlagRelative = 1

// readReparsePoint reads a junction or symlink target with FSCTL_GET_REPARSE_POINT.
func readReparsePoint(link string) (string, error) {
	p, err := windows.UTF16PtrFromString(link)
	if err != nil {
		return "", err
	}
	h, err := windows.CreateFile(
		p,
		0,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		nil,
		windows.OPEN_EXISTING,
		windows.FILE_FLAG_BACKUP_SEMANTICS|windows.FILE_FLAG_OPEN_REPARSE_POINT,
		0,
	)
	if err != nil {
		return "", err
	}
	defer windows.CloseHandle(h)

	buf := make([]byte, windows.MAXIMUM_REPARSE_DATA_BUFFER_SIZE)
	var n uint32
	if err := windows.DeviceIoControl(h, windows.FSCTL_GET_REPARSE_POINT, nil, 0, &buf[0], uint32(len(buf)), &n, nil); err != nil {
		return "", err
	}
	if n < 8 || int(n) > len(buf) {
		return "", errors.New("reparse data too short")
	}
	buf = buf[:n]
	tag := binary.LittleEndian.Uint32(buf[0:4])
	switch tag {
	case windows.IO_REPARSE_TAG_MOUNT_POINT:
		return mountPointTarget(link, buf[8:])
	case windows.IO_REPARSE_TAG_SYMLINK:
		return symlinkTarget(link, buf[8:])
	default:
		return "", errors.New("not a junction or symlink")
	}
}

func mountPointTarget(link string, data []byte) (string, error) {
	name, err := substituteName(data, 8)
	if err != nil {
		return "", err
	}
	return finishTarget(link, normalizeLinkPath(name), false), nil
}

func symlinkTarget(link string, data []byte) (string, error) {
	if len(data) < 12 {
		return "", errors.New("symlink reparse data too short")
	}
	name, err := substituteName(data, 12)
	if err != nil {
		return "", err
	}
	flags := binary.LittleEndian.Uint32(data[8:12])
	relative := flags&symlinkFlagRelative != 0
	if !relative {
		name = normalizeLinkPath(name)
	}
	return finishTarget(link, name, relative), nil
}

// substituteName reads the UTF-16 substitute name. pathAt is the byte offset
// of PathBuffer within data.
func substituteName(data []byte, pathAt int) (string, error) {
	if len(data) < 4 || pathAt > len(data) {
		return "", errors.New("reparse name too short")
	}
	off := binary.LittleEndian.Uint16(data[0:2])
	length := binary.LittleEndian.Uint16(data[2:4])
	if length%2 != 0 {
		return "", errors.New("odd reparse name length")
	}
	start := pathAt + int(off)
	end := start + int(length)
	if start < 0 || end > len(data) {
		return "", errors.New("reparse name out of range")
	}
	chars := make([]uint16, length/2)
	for i := range chars {
		chars[i] = binary.LittleEndian.Uint16(data[start+2*i:])
	}
	return windows.UTF16ToString(chars), nil
}

func finishTarget(link, name string, relative bool) string {
	if name == "" {
		return name
	}
	if relative || !filepath.IsAbs(name) {
		return filepath.Join(filepath.Dir(link), name)
	}
	return name
}
