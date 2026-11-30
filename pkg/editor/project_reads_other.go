//go:build !windows

package editor

import "os"

// openShared opens the file or directory at path for reading, as os.Open does. Only Windows stops a file another handle has open from being renamed or deleted, so elsewhere it is os.Open.
func openShared(path string) (*os.File, error) {
	return os.Open(path)
}
