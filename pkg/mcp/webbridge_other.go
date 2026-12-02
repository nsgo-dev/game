//go:build !(js && wasm) && !release

package mcp

import "github.com/nsgo-dev/nsgo/core"

func (b *Bridge) attachWebBridge(*core.Scope) func() {
	return func() {}
}
