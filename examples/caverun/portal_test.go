package main

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/nsgo-dev/game/pkg/online/liveops"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

type caveRunFakePortal struct {
	mu      sync.Mutex
	events  []string
	reward  bool
	err     error
	breakCh chan struct{}
}

func (f *caveRunFakePortal) record(ev string) {
	f.mu.Lock()
	f.events = append(f.events, ev)
	f.mu.Unlock()
}

func (f *caveRunFakePortal) snapshot() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.events)
}

func (f *caveRunFakePortal) LoadingFinished(context.Context) error { f.record("loading"); return nil }
func (f *caveRunFakePortal) GameplayStart(context.Context) error   { f.record("start"); return nil }
func (f *caveRunFakePortal) GameplayStop(context.Context) error    { f.record("stop"); return nil }
func (f *caveRunFakePortal) Happytime(context.Context) error       { f.record("happytime"); return nil }

func (f *caveRunFakePortal) CommercialBreak(ctx context.Context) error {
	f.record("break")
	if f.breakCh != nil {
		select {
		case <-f.breakCh:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return f.err
}

func (f *caveRunFakePortal) RewardedBreak(ctx context.Context) (bool, error) {
	f.record("rewarded")
	if f.breakCh != nil {
		select {
		case <-f.breakCh:
		case <-ctx.Done():
			return false, ctx.Err()
		}
	}
	return f.reward, f.err
}

func TestCaveRunPortalLifecycleBreakAndRewardedContinue(t *testing.T) {
	sdk := &caveRunFakePortal{reward: true}
	var g *caveRun
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		var err error
		g, err = newCaveRunWithPortal(cx, liveops.PortalOptions{
			Provider: liveops.PortalCrazyGames,
			SDK:      sdk,
			Timeout:  time.Second,
		})
		if err != nil {
			t.Fatal(err)
		}
		return g.render(cx)
	}, nsgotest.Size(960, 540), nsgotest.ManualFrames(), caveRunTestMediaOptions())

	// First asset group loading finishes -> LoadingFinished reaches portal SDK.
	app.WaitUntil(5*time.Second, func() bool {
		return slices.Contains(sdk.snapshot(), "loading")
	})

	// Enter play -> GameplayStart; pause -> GameplayStop.
	app.Post(func() { g.startGame() })
	app.WaitUntil(2*time.Second, func() bool {
		return slices.Contains(sdk.snapshot(), "start")
	})

	app.Post(func() { g.pauseGame() })
	app.WaitUntil(2*time.Second, func() bool {
		return slices.Contains(sdk.snapshot(), "stop")
	})

	// Simulate game over: denied rewarded ad keeps phase at game over; granted
	// rewarded ad revives explorer with 1 heart and resumes gameplay.
	app.Post(func() {
		g.level.hearts = 0
		g.level.outcome = outcomeGameOver
		g.level.callbacks.onLose(g.level.score, g.level.gemsCollected)
	})
	app.Settle()

	sdk.reward = false
	sdk.err = errors.New("no fill")
	app.Post(func() { g.continueWithReward() })
	app.WaitUntil(2*time.Second, func() bool {
		return slices.Contains(sdk.snapshot(), "rewarded")
	})
	app.Settle()
	var phaseAfterFail gamePhase
	app.Post(func() { phaseAfterFail = g.phase.GetUntracked() })
	app.Settle()
	if phaseAfterFail != phaseGameOver {
		t.Fatalf("phase after failed rewarded ad = %v, want phaseGameOver", phaseAfterFail)
	}

	// Now grant the rewarded ad -> explorer revives with 1 heart.
	sdk.reward = true
	sdk.err = nil
	app.Post(func() { g.continueWithReward() })
	app.WaitUntil(2*time.Second, func() bool {
		var p gamePhase
		app.Post(func() { p = g.phase.GetUntracked() })
		app.Settle()
		return p == phasePlaying
	})
	var hearts int
	app.Post(func() { hearts = g.hearts.GetUntracked() })
	app.Settle()
	if hearts != 1 {
		t.Fatalf("hearts after rewarded continue = %d, want 1", hearts)
	}

	// Restart runs a commercial break that pauses loop, suspends mixer and resets held input.
	gate := make(chan struct{})
	sdk.breakCh = gate
	var (
		pausedMid bool
		mutedMid  bool
		heldMid   bool
	)
	app.Post(func() {
		g.actions.Press(actionJump)
		g.restartGame()
		pausedMid = g.loop.Paused
		mutedMid = g.mixer.Suspended()
		heldMid = g.actions.Pressed(actionJump)
	})
	app.Settle()
	if !pausedMid || !mutedMid || heldMid {
		t.Fatalf("during restart break: paused=%v muted=%v held=%v, want true/true/false", pausedMid, mutedMid, heldMid)
	}
	close(gate)
	app.WaitUntil(2*time.Second, func() bool {
		var paused bool
		app.Post(func() { paused = g.loop.Paused })
		app.Settle()
		return !paused && slices.Contains(sdk.snapshot(), "break")
	})
}
