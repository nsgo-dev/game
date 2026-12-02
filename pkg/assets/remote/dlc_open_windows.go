//go:build windows

package remote

import (
	"os"
	"syscall"
)

// openSharedForDelete opens path for reading with FILE_SHARE_DELETE, which os.Open leaves out on Windows. Without it a mounted pack holds its cache file locked: Remove of a pack that failed re-verification, a newer DLCManager deleting an incompatible pack, and the cache directory's own cleanup all fail with "being used by another process". With it the cache file can be deleted or replaced while the mount keeps reading the bytes it verified, as it can on Unix (#546).
func openSharedForDelete(path string) (*os.File, error) {
	p, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return nil, &os.PathError{Op: "open", Path: path, Err: err}
	}
	h, err := syscall.CreateFile(p, syscall.GENERIC_READ, syscall.FILE_SHARE_READ|syscall.FILE_SHARE_WRITE|syscall.FILE_SHARE_DELETE, nil, syscall.OPEN_EXISTING, syscall.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		return nil, &os.PathError{Op: "open", Path: path, Err: err}
	}
	return os.NewFile(uintptr(h), path), nil
}
