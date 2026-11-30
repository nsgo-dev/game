//go:build !windows

package editor

import "os"

func replaceAtomicFile(from, to string) error { return os.Rename(from, to) }
