//go:build windows

package refs

import (
	"errors"
	"syscall"
)

// errorSharingViolation is Windows' ERROR_SHARING_VIOLATION: another process has the file open.
const errorSharingViolation syscall.Errno = 32

// fileInUse reports whether err is Windows refusing a rename because another process has the file open.
func fileInUse(err error) bool {
	return errors.Is(err, errorSharingViolation) || errors.Is(err, syscall.ERROR_ACCESS_DENIED)
}
