// Command crowdroom demonstrates ai.NavCrowd steering 64 pathfind.NavAgents across two rooms
// connected by a doorway on a dynamic pathfind.TiledNavMesh with ORCA local avoidance, cached
// navmesh boundary walls, and surface separation.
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
