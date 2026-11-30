//go:build !windows

package refs

// fileInUse reports whether err is a rename refused because another process has the file open, which only Windows does.
func fileInUse(error) bool { return false }
