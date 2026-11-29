//go:build !windows

package save

import (
	"errors"
	"syscall"
)

// isDiskFull reports whether err is ENOSPC, which a file write returns when the file system is full.
func isDiskFull(err error) bool { return errors.Is(err, syscall.ENOSPC) }
