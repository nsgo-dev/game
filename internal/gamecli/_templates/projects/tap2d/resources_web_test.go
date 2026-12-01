//go:build js && wasm

package main

import (
	"testing"

	// Link NSGo's web host so `nsgo test -target web` runs these tests in a
	// browser fetching resources/data/difficulty.yaml over HTTP.
	_ "github.com/nsgo-dev/nsgo"
)

func configureTapResources(t *testing.T) {
	t.Helper()
}
