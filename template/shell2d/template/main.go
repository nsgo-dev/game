// Command cometcatch is an NSGo app with an arcade game as one of its pages: Home, Settings, Stats and Credits are ordinary NSGo pages on a navigation stack, and Play pushes a dodge-and-collect game that pauses while a page covers it and keeps a run left in progress for Continue.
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
