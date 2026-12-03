package liveops

import (
	"errors"
	"fmt"
	"sync"
	"time"
)

// AdKind identifies a host ad placement.
type AdKind string

// Ad kinds an AdHost can be asked to show.
const (
	Rewarded     AdKind = "rewarded"
	Interstitial AdKind = "interstitial"
	Banner       AdKind = "banner"
)

// AdResult is what Ads reports to the game once a show finishes.
type AdResult string

// Ad results. AdRewarded is reported only for a rewarded ad watched to the end; AdShown for an interstitial that closed normally.
const (
	AdRewarded AdResult = "rewarded"
	AdShown    AdResult = "shown"
	AdSkipped  AdResult = "skipped"
	AdNoFill   AdResult = "no_fill"
	AdFailed   AdResult = "failed"
	AdCapped   AdResult = "capped"
)

var (
	// ErrAdNoFill is the error an AdHost returns or passes to done when the platform has no ad to show; Ads reports it as AdNoFill.
	ErrAdNoFill = errors.New("liveops: no ad fill")
	// ErrAdBusy is returned when a show is requested while another ad is still showing.
	ErrAdBusy = errors.New("liveops: an ad is already showing")
	// ErrAdPlacement is returned when Ads was built from an AdsConfig with placements and a show names a placement the config does not declare, or one declared with another kind.
	ErrAdPlacement = errors.New("liveops: unknown ad placement")
	// ErrAdUnsupported is returned by HideBanner when the host cannot hide banners.
	ErrAdUnsupported = errors.New("liveops: ad host cannot hide banners")
	errNilAdHost     = errors.New("liveops: nil ad host")
)

// AdHost is the host platform bridge. placement is the placement's unitId when Ads was built by NewAds from an AdsConfig that declares placements, and the name the game passed otherwise. Show must invoke done at most once, with ended true only when a rewarded video played to the end; Ads ignores any further calls. An error wrapping ErrAdNoFill means the platform had no ad to show.
type AdHost interface {
	Show(kind AdKind, placement string, done func(ended bool, err error)) error
}

// AdBannerHost is an AdHost that can hide a banner it showed, such as MiniGameAdHost. placement is the same name or unitId Show received.
type AdBannerHost interface {
	HideBanner(placement string) error
}

// AdsOptions wires an AdHost to the game lifecycle. Config supplies the interstitial cap, interval and placements declared in ads.yaml.
type AdsOptions struct {
	Host       AdHost
	Config     *AdsConfig
	Disabled   func() bool
	Now        func() time.Time
	Pause      func(bool)
	Mute       func(bool)
	ResetInput func()
}

// NewAds constructs an Ads lifecycle wrapper from a validated configuration. When Config declares placements, every show must name one of them with the matching kind, and the host receives its unitId.
func NewAds(options AdsOptions) *Ads {
	a := &Ads{Host: options.Host, Disabled: options.Disabled, Now: options.Now, Pause: options.Pause, Mute: options.Mute, ResetInput: options.ResetInput}
	if options.Config != nil {
		a.InterstitialInterval = options.Config.InterstitialInterval
		a.InterstitialCap = options.Config.InterstitialCap
		if len(options.Config.Placements) > 0 {
			a.placements = make(map[string]AdPlacement, len(options.Config.Placements))
			for _, p := range options.Config.Placements {
				a.placements[p.Name] = p
			}
		}
	}
	return a
}

// Ads enforces reward correctness and interstitial frequency limits around a host ad API. Only one ad shows at a time: a show requested while another is active reports AdFailed and returns ErrAdBusy.
type Ads struct {
	Host                 AdHost
	InterstitialInterval time.Duration
	InterstitialCap      int
	Disabled             func() bool
	Now                  func() time.Time
	Pause                func(bool)
	Mute                 func(bool)
	ResetInput           func()
	mu                   sync.Mutex
	shown                int
	last                 time.Time
	active               bool
	// placements maps the placement names NewAds read from an AdsConfig to their declarations; nil passes the game's placement name to the host unchanged.
	placements map[string]AdPlacement
}

// unit returns the name the host is asked to show for placement: its unitId when NewAds read placements from an AdsConfig, and placement itself otherwise.
func (a *Ads) unit(kind AdKind, placement string) (string, error) {
	if a.placements == nil {
		return placement, nil
	}
	p, ok := a.placements[placement]
	if !ok || p.Kind != kind {
		return "", fmt.Errorf("%w: %q is not a declared %s placement", ErrAdPlacement, placement, kind)
	}
	return p.UnitID, nil
}

func (a *Ads) now() time.Time {
	if a.Now != nil {
		return a.Now()
	}
	return time.Now()
}

// ShowRewarded shows a rewarded placement and reports AdRewarded only when the host says playback ended, at most once per show.
func (a *Ads) ShowRewarded(placement string, done func(AdResult)) error {
	if a == nil || a.Host == nil {
		return errNilAdHost
	}
	if done == nil {
		done = func(AdResult) {}
	}
	unit, err := a.unit(Rewarded, placement)
	if err != nil {
		done(AdFailed)
		return err
	}
	a.mu.Lock()
	if a.active {
		a.mu.Unlock()
		done(AdFailed)
		return ErrAdBusy
	}
	a.active = true
	a.mu.Unlock()
	return a.show(Rewarded, unit, done)
}

// ShowInterstitial enforces Disabled, the per-session cap and the minimum interval, reporting AdCapped when any of them blocks the show.
func (a *Ads) ShowInterstitial(placement string, done func(AdResult)) error {
	if a == nil || a.Host == nil {
		return errNilAdHost
	}
	if done == nil {
		done = func(AdResult) {}
	}
	unit, err := a.unit(Interstitial, placement)
	if err != nil {
		done(AdFailed)
		return err
	}
	if a.Disabled != nil && a.Disabled() {
		done(AdCapped)
		return nil
	}
	now := a.now()
	a.mu.Lock()
	if a.active {
		a.mu.Unlock()
		done(AdFailed)
		return ErrAdBusy
	}
	capped := (a.InterstitialCap > 0 && a.shown >= a.InterstitialCap) || (a.InterstitialInterval > 0 && !a.last.IsZero() && now.Sub(a.last) < a.InterstitialInterval)
	if !capped {
		a.shown++
		a.last = now
		a.active = true
	}
	a.mu.Unlock()
	if capped {
		done(AdCapped)
		return nil
	}
	return a.show(Interstitial, unit, done)
}

// ShowBanner asks the host to show a banner placement, which stays on screen until HideBanner. Banners do not consume the interstitial frequency budget, but share the same pause/mute/overlap lifecycle while the host reports the show operation.
func (a *Ads) ShowBanner(placement string, done func(AdResult)) error {
	if a == nil || a.Host == nil {
		return errNilAdHost
	}
	if done == nil {
		done = func(AdResult) {}
	}
	unit, err := a.unit(Banner, placement)
	if err != nil {
		done(AdFailed)
		return err
	}
	if a.Disabled != nil && a.Disabled() {
		done(AdCapped)
		return nil
	}
	a.mu.Lock()
	if a.active {
		a.mu.Unlock()
		done(AdFailed)
		return ErrAdBusy
	}
	a.active = true
	a.mu.Unlock()
	return a.show(Banner, unit, done)
}

// HideBanner hides a banner placement ShowBanner showed. It returns ErrAdUnsupported when the host does not implement AdBannerHost, and ErrAdPlacement for a placement the config does not declare as a banner.
func (a *Ads) HideBanner(placement string) error {
	if a == nil || a.Host == nil {
		return errNilAdHost
	}
	unit, err := a.unit(Banner, placement)
	if err != nil {
		return err
	}
	h, ok := a.Host.(AdBannerHost)
	if !ok {
		return ErrAdUnsupported
	}
	return h.HideBanner(unit)
}

// show runs one host show with a.active already set, pausing the game and resetting input around it and reporting exactly one result.
func (a *Ads) show(kind AdKind, placement string, done func(AdResult)) error {
	var once sync.Once
	finish := func(r AdResult) {
		once.Do(func() {
			a.mu.Lock()
			a.active = false
			a.mu.Unlock()
			if a.Pause != nil {
				a.Pause(false)
			}
			if a.Mute != nil {
				a.Mute(false)
			}
			done(r)
		})
	}
	if a.Pause != nil {
		a.Pause(true)
	}
	if a.Mute != nil {
		a.Mute(true)
	}
	if a.ResetInput != nil {
		a.ResetInput()
	}
	err := a.Host.Show(kind, placement, func(ended bool, err error) {
		switch {
		case err != nil:
			finish(failure(err))
		case kind != Rewarded:
			finish(AdShown)
		case ended:
			finish(AdRewarded)
		default:
			finish(AdSkipped)
		}
	})
	if err != nil {
		finish(failure(err))
	}
	return err
}

func failure(err error) AdResult {
	if errors.Is(err, ErrAdNoFill) {
		return AdNoFill
	}
	return AdFailed
}
