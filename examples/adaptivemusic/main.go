// Command adaptivemusic demonstrates resource.Music and sound.Mixer.Interactive with bar-synced exploration/combat transitions, a transition stinger, synchronized layered stems, and beat callbacks.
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
