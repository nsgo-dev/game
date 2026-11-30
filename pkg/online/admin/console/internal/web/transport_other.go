//go:build !js

package main

import "net/http"

// withCredentials does nothing outside a browser, where the client's cookie jar holds the sessions.
func withCredentials(*http.Request, bool) {}
