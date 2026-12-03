// Command gemgarden is a match-3 puzzle game built with NSGo and game: swap neighboring gems to make lines of three or more, clear jelly, crates and ice, and collect colors across two packs of levels on a level map.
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
