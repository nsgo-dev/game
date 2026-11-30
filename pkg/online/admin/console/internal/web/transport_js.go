//go:build js

package main

import "net/http"

// withCredentials asks the browser to send the session cookie of another origin's admin listener with req, and to keep the one its answer sets; the console's own origin sends it by default.
func withCredentials(req *http.Request, crossOrigin bool) {
	if crossOrigin {
		req.Header.Set("js.fetch:credentials", "include")
	}
}
