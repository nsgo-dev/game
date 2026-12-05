// Command toppleyard is a 2D physics puzzle built with NSGo and game: drag back a slingshot to topple stacks of wood, stone and glass and clear every target in as few launches as you can.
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
