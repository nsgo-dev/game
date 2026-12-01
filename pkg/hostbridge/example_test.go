package hostbridge_test

import (
	"fmt"

	"github.com/nsgo-dev/game"
	"github.com/nsgo-dev/game/pkg/hostbridge"
	"github.com/nsgo-dev/game/pkg/sound"
	"github.com/nsgo-dev/nsgo/core"
)

// Attach connects the game loop and mixer to an embedding page's pause and mute events, and the bridge reports loading and gameplay changes back. The example is compiled but not run: it needs a running NSGo app scope with a loop and a mixer.
func ExampleAttach() {
	var (
		cx    *core.Scope
		loop  *game.Loop
		mixer *sound.Mixer
	)
	bridge := hostbridge.Attach(cx, loop, mixer)
	bridge.LoadingProgress(5, 10)
	bridge.Loaded()
	bridge.GameplayStarted()
	fmt.Println(bridge != nil)
}
