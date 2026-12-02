//go:build !unix && !js

package main

import "os"

// notifyUpgrade is a no-op outside Unix, where SIGUSR2 and descriptor-passing
// upgrades are unsupported.
func notifyUpgrade() (<-chan os.Signal, func()) {
	return nil, func() {}
}
