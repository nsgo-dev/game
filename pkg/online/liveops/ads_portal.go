package liveops

import (
	"context"
	"fmt"

	"github.com/nsgo-dev/nsgo/core"
)

// AdHost returns an AdHost that shows Ads' rewarded ads as this portal's rewarded breaks and its interstitials as commercial breaks, so a web game gets Ads' show IDs, caps and analytics over Poki or CrazyGames. A show shares the portal's one-break-at-a-time guard, returning ErrPortalBusy during another break, and its Timeout, but not its Hooks, since Ads suspends the game itself. done runs on cx's engine goroutine when cx is non-nil. A portal with no provider or a closed one fails every show with ErrAdUnavailable, and banners fail with it too, as the portals show none.
func (p *Portal) AdHost(cx *core.Scope) AdHost {
	return &portalAdHost{portal: p, cx: cx}
}

type portalAdHost struct {
	portal *Portal
	cx     *core.Scope
}

// Show implements AdHost; the placement is unused, as portal breaks have no units.
func (h *portalAdHost) Show(kind AdKind, _ string, done func(ended bool, err error)) error {
	p := h.portal
	if p.disabled() {
		return ErrAdUnavailable
	}
	if kind != Rewarded && kind != Interstitial {
		return fmt.Errorf("%w: web portals show no %s ads", ErrAdUnavailable, kind)
	}
	if !p.acquireBreak() {
		return ErrPortalBusy
	}
	c, cancel := context.WithTimeout(p.lifecycleContext(), p.timeout())
	go func() {
		var (
			ended bool
			err   error
		)
		if kind == Rewarded {
			ended, err = runRewardedWithContext(c, p.SDK.RewardedBreak)
		} else {
			err = runWithContext(c, p.SDK.CommercialBreak)
		}
		cancel()
		finish := func() {
			p.releaseBreak()
			done(ended, err)
		}
		if h.cx != nil {
			h.cx.Post(finish)
			return
		}
		finish()
	}()
	return nil
}
