package liveops

import (
	"context"
	"errors"
	"sync"
	"time"
)

// PortalProvider identifies a web-game hosting portal. None is safe on native
// targets and in tests.
type PortalProvider uint8

// The supported portals.
const (
	// PortalNone is no portal: every Portal method does nothing.
	PortalNone PortalProvider = iota
	// PortalPoki is Poki.
	PortalPoki
	// PortalCrazyGames is CrazyGames.
	PortalCrazyGames
)

// PortalSDK is the small provider seam used by Portal. Web adapters call the
// corresponding JavaScript SDK methods, while tests can use a deterministic fake.
type PortalSDK interface {
	LoadingFinished(context.Context) error
	GameplayStart(context.Context) error
	GameplayStop(context.Context) error
	CommercialBreak(context.Context) error
	RewardedBreak(context.Context) (bool, error)
}

// PortalHooks owns game-side state that must be suspended during an ad break. Before a break Portal calls Pause, Mute and ResetInput, in that order; after it, whether the break succeeded, failed or timed out, Unmute and Resume. A nil hook is skipped.
type PortalHooks struct {
	Pause      func()
	Resume     func()
	Mute       func()
	Unmute     func()
	ResetInput func()
}

// Portal coordinates portal SDK calls with the game pause, audio and input lifecycle. Provider and SDK select the portal; Timeout bounds each SDK call (10 seconds when zero), and the SDK must return once its context ends.
type Portal struct {
	Provider PortalProvider
	SDK      PortalSDK
	Hooks    PortalHooks
	Timeout  time.Duration
	mu       sync.Mutex
	playing  bool
}

func (p *Portal) timeout() time.Duration {
	if p.Timeout > 0 {
		return p.Timeout
	}
	return 10 * time.Second
}

// LoadingFinished reports that the first playable scene is ready.
func (p *Portal) LoadingFinished(ctx context.Context) error {
	if p == nil || p.Provider == PortalNone || p.SDK == nil {
		return nil
	}
	c, cancel := context.WithTimeout(ctx, p.timeout())
	defer cancel()
	return p.SDK.LoadingFinished(c)
}

// GameplayStart tells the web portal's SDK that gameplay has started; it does nothing without a portal.
func (p *Portal) GameplayStart(ctx context.Context) error {
	if p == nil || p.Provider == PortalNone || p.SDK == nil {
		return nil
	}
	c, cancel := context.WithTimeout(ctx, p.timeout())
	defer cancel()
	p.mu.Lock()
	p.playing = true
	p.mu.Unlock()
	return p.SDK.GameplayStart(c)
}

// GameplayStop tells the web portal's SDK that gameplay has stopped, so the portal may show ads; it does nothing without a portal.
func (p *Portal) GameplayStop(ctx context.Context) error {
	if p == nil || p.Provider == PortalNone || p.SDK == nil {
		return nil
	}
	c, cancel := context.WithTimeout(ctx, p.timeout())
	defer cancel()
	p.mu.Lock()
	p.playing = false
	p.mu.Unlock()
	return p.SDK.GameplayStop(c)
}

func (p *Portal) suspend() func() {
	if p.Hooks.Pause != nil {
		p.Hooks.Pause()
	}
	if p.Hooks.Mute != nil {
		p.Hooks.Mute()
	}
	if p.Hooks.ResetInput != nil {
		p.Hooks.ResetInput()
	}
	return func() {
		if p.Hooks.Unmute != nil {
			p.Hooks.Unmute()
		}
		if p.Hooks.Resume != nil {
			p.Hooks.Resume()
		}
	}
}

// Break runs a commercial break and restores game state even when the SDK
// fails or times out.
func (p *Portal) Break(ctx context.Context) error {
	if p == nil || p.Provider == PortalNone || p.SDK == nil {
		return nil
	}
	restore := p.suspend()
	defer restore()
	c, cancel := context.WithTimeout(ctx, p.timeout())
	defer cancel()
	return p.SDK.CommercialBreak(c)
}

// Rewarded runs an opt-in break and returns true only when the provider grants
// the reward. SDK errors and timeouts never grant it.
func (p *Portal) Rewarded(ctx context.Context) (bool, error) {
	if p == nil || p.Provider == PortalNone || p.SDK == nil {
		return false, nil
	}
	restore := p.suspend()
	defer restore()
	c, cancel := context.WithTimeout(ctx, p.timeout())
	defer cancel()
	granted, err := p.SDK.RewardedBreak(c)
	if err != nil {
		return false, err
	}
	if err := c.Err(); err != nil {
		// The SDK reported a grant after the break had already timed out or been canceled.
		return false, err
	}
	return granted, nil
}

// ErrPortalTimeout is the error of a portal SDK call that ran past Portal.Timeout.
var ErrPortalTimeout = context.DeadlineExceeded

// Validate rejects an incomplete configured portal.
func (p *Portal) Validate() error {
	if p == nil {
		return nil
	}
	if p.Provider != PortalNone && p.SDK == nil {
		return errors.New("liveops: portal SDK is required")
	}
	return nil
}
