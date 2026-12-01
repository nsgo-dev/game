//go:build js || android || ios

package main

import (
	"time"

	"github.com/nsgo-dev/nsgo/core"
)

type modHost struct{}

func handleModSDK() bool                  { return false }
func (g *caveRun) initMods(*core.Scope)   {}
func (g *caveRun) stepMods(time.Duration) {}
func (g *caveRun) emitModEvent(string, any) {
}
func (g *caveRun) renderModHUDPanels() core.Node { return nil }
