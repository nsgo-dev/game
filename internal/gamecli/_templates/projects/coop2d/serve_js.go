//go:build js

package main

import (
	"errors"
	"io"
)

// serve refuses to run the dedicated server in a browser, which cannot listen for connections.
func serve(string, io.Writer) error {
	return errors.New("coop: the dedicated server does not run in a browser")
}
