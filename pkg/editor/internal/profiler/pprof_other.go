//go:build js || wasip1 || android || ios

package profiler

import "errors"

var errPprofDesktopOnly = errors.New("editor: Open in pprof is only available on desktop")

func launchPprofHTTP(string) error {
	return errPprofDesktopOnly
}
