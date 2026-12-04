// Command mygame is a survivors-like built with NSGo and game: one ten-minute stage of swarming enemies, weapons that fire on their own, XP gems, level-up upgrades with an evolution, an elite's chest and a final boss.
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
