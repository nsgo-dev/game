//go:build windows

package save

import (
	"errors"
	"syscall"
)

// isDiskFull reports whether err is a Windows ERROR_DISK_FULL (112) or ERROR_HANDLE_DISK_FULL (39), which a file write returns when the volume is full.
func isDiskFull(err error) bool {
	var errno syscall.Errno
	return errors.As(err, &errno) && (errno == 112 || errno == 39)
}
