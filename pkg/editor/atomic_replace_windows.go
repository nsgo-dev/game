package editor

import (
	"errors"
	"os"
	"syscall"
	"time"
)

// ERROR_SHARING_VIOLATION is returned for a file open without delete sharing.
const errorSharingViolation syscall.Errno = 32

func replaceAtomicFile(from, to string) error {
	// MoveFileEx can return either of these errors while a reader holds the
	// destination open. Retry the rename without deleting the old file.
	deadline := time.Now().Add(500 * time.Millisecond)
	for {
		err := os.Rename(from, to)
		if !errors.Is(err, errorSharingViolation) && !errors.Is(err, syscall.ERROR_ACCESS_DENIED) {
			return err
		}
		left := time.Until(deadline)
		if left <= 0 {
			return err
		}
		time.Sleep(min(left, 20*time.Millisecond))
	}
}
