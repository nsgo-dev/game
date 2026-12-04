// Command thistleacre is a small farming and life sim built with NSGo and game: a farm to till, plant, water and harvest through a 28-day season, a shop with opening hours, a villager who keeps a daily schedule, a workbench, a shipping bin paid out each night and a save at the end of every day.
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
