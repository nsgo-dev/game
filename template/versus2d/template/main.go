// Command mygame is an online 2D versus duel with rollback netcode, built with NSGo and game. Run with -serve :8443, it is the relay players connect through instead.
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
		if err := serve(launch.Serve, os.Stdout); err != nil {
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
