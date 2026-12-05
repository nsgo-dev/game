//go:build js

package main

import (
	"errors"
	"io"
)

// serve refuses to run the server in a browser, which cannot listen for connections.
func serve(string, string, io.Writer) error {
	return errors.New("league: the server does not run in a browser")
}
