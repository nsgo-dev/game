// Command marketgarden is a merge game built with NSGo and game: drag two equal items together to make the next of their chain, tap generators for new items with energy that refills over time, and fill orders for coins and XP that open more of the board.
package main

import "github.com/nsgo-dev/nsgo"

func main() {
	nsgo.Run(Root,
		nsgo.WindowSize(Project.WindowSize()),
		nsgo.WindowConstraints(Project.WindowConstraints()),
		nsgo.Appearance(Project.Appearance()),
		nsgo.WindowTitleBar(Project.TitleBar(), 0),
	)
}
