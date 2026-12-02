// Package hostbridge is experimental: its API and documented formats may change in a minor release; see https://nsgo.games/docs/stability/.
//
// Package hostbridge connects a game's loop and mixer to an embedding page.
package hostbridge

import (
	"github.com/nsgo-dev/game"
	"github.com/nsgo-dev/game/pkg/assets"
	"github.com/nsgo-dev/game/pkg/sound"
	"github.com/nsgo-dev/nsgo/core"
)

// Host event names. The embedding page sends EventPause, EventResume, EventMute and EventUnmute; the game posts the others.
const (
	// EventPause asks the game to pause its loop.
	EventPause = "pause"
	// EventResume ends a host pause; the loop resumes unless the game had paused it before.
	EventResume = "resume"
	// EventMute asks the game to suspend its mixer.
	EventMute = "mute"
	// EventUnmute resumes a mixer suspended by EventMute.
	EventUnmute = "unmute"
	// EventLoadingProgress carries {"loaded": n, "total": n} bytes or items.
	EventLoadingProgress = "loadingProgress"
	// EventLoaded reports that loading finished.
	EventLoaded = "loaded"
	// EventGameplayStart reports that the player is in gameplay.
	EventGameplayStart = "gameplayStart"
	// EventGameplayStop reports that gameplay stopped, such as at a menu or game over.
	EventGameplayStop = "gameplayStop"
)

// Bridge exposes the host embedding contract.
type Bridge struct {
	cx         *core.Scope
	loop       *game.Loop
	mixer      *sound.Mixer
	wasPaused  bool
	hostPaused bool
	resumeMute func()
}

// Attach listens for the stable pause and mute events sent by an embedding host.
func Attach(cx *core.Scope, loop *game.Loop, mixer *sound.Mixer) *Bridge {
	b := &Bridge{cx: cx, loop: loop, mixer: mixer}
	if cx == nil {
		return b
	}
	cx.OnHostEvent(EventPause, func(any) {
		if loop != nil {
			if !b.hostPaused {
				b.wasPaused = loop.Paused
				b.hostPaused = true
			}
			loop.SetPaused(true)
		}
	})
	cx.OnHostEvent(EventResume, func(any) {
		if loop != nil && b.hostPaused {
			if !b.wasPaused {
				loop.SetPaused(false)
			}
			b.hostPaused = false
		}
	})
	cx.OnHostEvent(EventMute, func(any) {
		if mixer != nil && b.resumeMute == nil {
			b.resumeMute = mixer.Suspend()
		}
	})
	cx.OnHostEvent(EventUnmute, func(any) {
		if b.resumeMute != nil {
			b.resumeMute()
			b.resumeMute = nil
		}
	})
	return b
}

// WatchGroup reports g's loading progress to the host and posts EventLoaded once g finishes.
//
// It posts EventLoadingProgress whenever the group's loaded or total count changes, including the counts it starts with, and follows the group until the bridge's owner is disposed. Call it once with the first group the game loads, so a page's loader can show the game's asset loading after the module download. It does nothing without a scope or with a nil group; without an embedding host the posts are dropped.
func (b *Bridge) WatchGroup(g *assets.Group) {
	if b == nil || b.cx == nil || g == nil {
		return
	}
	var (
		lastLoaded, lastTotal int
		loadedReported        bool
	)
	b.cx.Effect(func() {
		loaded, total := g.Loaded(), g.Total()
		done := g.Done()
		if loaded == lastLoaded && total == lastTotal && !(done && !loadedReported) {
			return
		}
		lastLoaded, lastTotal = loaded, total
		b.LoadingProgress(int64(loaded), int64(total))
		if done && !loadedReported {
			loadedReported = true
			b.Loaded()
		}
	})
}

// LoadingProgress reports loading progress to the host.
func (b *Bridge) LoadingProgress(loaded, total int64) {
	if b != nil && b.cx != nil {
		b.cx.PostHost(EventLoadingProgress, map[string]int64{"loaded": loaded, "total": total})
	}
}

// Loaded reports that loading finished.
func (b *Bridge) Loaded() {
	if b != nil && b.cx != nil {
		b.cx.PostHost(EventLoaded, nil)
	}
}

// GameplayStarted reports gameplay start to the host.
func (b *Bridge) GameplayStarted() {
	if b != nil && b.cx != nil {
		b.cx.PostHost(EventGameplayStart, nil)
	}
}

// GameplayStopped reports gameplay stop to the host.
func (b *Bridge) GameplayStopped() {
	if b != nil && b.cx != nil {
		b.cx.PostHost(EventGameplayStop, nil)
	}
}
