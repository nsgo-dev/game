//go:build !windows

package remote

import "os"

// openSharedForDelete opens path for reading; on Unix an open file never stops it being removed or replaced.
func openSharedForDelete(path string) (*os.File, error) {
	return os.Open(path)
}
