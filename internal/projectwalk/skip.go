package projectwalk

import "strings"

// SkipDir reports whether a project walk skips a directory by name.
func SkipDir(name string) bool {
	return strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_") || name == "testdata"
}
