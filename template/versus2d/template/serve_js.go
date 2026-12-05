//go:build js

package main

import (
	"errors"
	"io"
)

// serve refuses to run the relay in a browser, which cannot listen for connections.
func serve(string, io.Writer) error {
	return errors.New("versus: the relay does not run in a browser")
}
