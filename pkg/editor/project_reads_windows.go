//go:build windows

package editor

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

// openShared opens the file or directory at path for reading as os.Open does, but shares delete access as well as read and write access: Go's os.Open leaves FILE_SHARE_DELETE out, and while a handle without it is open, Windows refuses to rename the file, replace it with another (as an atomic save does) or delete it, with "The process cannot access the file because it is being used by another process".
func openShared(path string) (*os.File, error) {
	name, err := sharedOpenName(path)
	if err != nil {
		return nil, &os.PathError{Op: "open", Path: path, Err: err}
	}
	p, err := syscall.UTF16PtrFromString(name)
	if err != nil {
		return nil, &os.PathError{Op: "open", Path: path, Err: err}
	}
	h, err := syscall.CreateFile(p,
		syscall.GENERIC_READ,
		syscall.FILE_SHARE_READ|syscall.FILE_SHARE_WRITE|syscall.FILE_SHARE_DELETE,
		nil,
		syscall.OPEN_EXISTING,
		// FILE_FLAG_BACKUP_SEMANTICS lets CreateFile open a directory, which ReadDir then lists, as os.Open does.
		syscall.FILE_ATTRIBUTE_NORMAL|syscall.FILE_FLAG_BACKUP_SEMANTICS,
		0)
	if err != nil {
		return nil, &os.PathError{Op: "open", Path: path, Err: err}
	}
	return os.NewFile(uintptr(h), path), nil
}

// sharedOpenName returns path as CreateFile takes it: absolute, and with the \\?\ prefix when it is too long for the Windows path limit, as os.Open adds it.
func sharedOpenName(path string) (string, error) {
	if path == "" {
		return "", syscall.ERROR_FILE_NOT_FOUND
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	if len(abs) < 248 || strings.HasPrefix(abs, `\\`) {
		return abs, nil
	}
	return `\\?\` + abs, nil
}
