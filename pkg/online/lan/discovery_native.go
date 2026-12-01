//go:build !(js && wasm)

package lan

import "github.com/nsgo-dev/nsgo/core"

func scopeDiscoveryHost(cx *core.Scope) (discoveryHost, error) {
	if cx == nil {
		return nil, ErrDiscoveryUnavailable
	}
	return cx, nil
}
