package editor

import (
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"time"
)

// ERROR_SHARING_VIOLATION is returned for a file open without delete sharing.
const errorSharingViolation syscall.Errno = 32

func replaceAtomicFile(from, to string) error {
	// Both paths are in the destination directory. Root.Rename can replace a
	// file open with delete sharing, as the editor's background readers use.
	root, err := os.OpenRoot(filepath.Dir(to))
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	fromName, toName := filepath.Base(from), filepath.Base(to)

	// A reader without delete sharing can still prevent replacement.
	deadline := time.Now().Add(500 * time.Millisecond)
	for {
		err := root.Rename(fromName, toName)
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
