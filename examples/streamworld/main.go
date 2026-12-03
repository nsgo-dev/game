// Command streamworld demonstrates partitioning a large 2D scene into streamed
// cells with a coarse far grid, per-frame read and instance budgets, Wait
// source reporting, runtime data layers, and persistent object state surviving
// cell unload and reload.
package main

import (
	"github.com/nsgo-dev/nsgo"
	"github.com/nsgo-dev/nsgo/core"
)

func main() {
	nsgo.Run(
		Root,
		nsgo.WindowSize(VirtualWidth, VirtualHeight),
		nsgo.Appearance(core.AppearanceDark),
		nsgo.WindowConstraints(core.WindowConstraints{MinWidth: VirtualWidth / 2, MinHeight: VirtualHeight / 2}),
	)
}
