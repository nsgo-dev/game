// Command mygame is a 2D arcade score-chaser built with NSGo and game, with guest accounts and global and weekly online leaderboards. Run with -serve :8443, it is the game's account and leaderboard server instead.
package main

import (
	"fmt"
	"os"

	"github.com/nsgo-dev/nsgo"
)

// launch is the command line the game was started with.
var launch = parseLaunch(os.Args[1:])

func main() {
	if launch.Serve != "" {
		if err := serve(launch.Serve, launch.Data, os.Stdout); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	nsgo.Run(Root,
		nsgo.WindowSize(Project.WindowSize()),
		nsgo.WindowConstraints(Project.WindowConstraints()),
		nsgo.Appearance(Project.Appearance()),
		nsgo.WindowTitleBar(Project.TitleBar(), 0),
	)
}
