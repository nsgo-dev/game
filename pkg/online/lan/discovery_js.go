//go:build js && wasm

package lan

import "github.com/nsgo-dev/nsgo/core"

func scopeDiscoveryHost(*core.Scope) (discoveryHost, error) {
	return nil, ErrDiscoveryUnavailable
}
