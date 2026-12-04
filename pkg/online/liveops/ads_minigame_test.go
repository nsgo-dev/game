package liveops

import (
	"errors"
	"testing"
)

// fakeMiniGameAd keeps every promise callback for the test to settle and records the handlers registered on it.
type fakeMiniGameAd struct {
	shows   []func(error)
	loads   []func(error)
	onClose []func(bool)
	onError []func(error)
	hidden  int
}

func (a *fakeMiniGameAd) Load(done func(error)) { a.loads = append(a.loads, done) }
func (a *fakeMiniGameAd) Show(done func(error)) { a.shows = append(a.shows, done) }
func (a *fakeMiniGameAd) Hide()                 { a.hidden++ }
func (a *fakeMiniGameAd) OnClose(fn func(bool)) { a.onClose = append(a.onClose, fn) }
func (a *fakeMiniGameAd) OnError(fn func(error)) {
	a.onError = append(a.onError, fn)
}

// close fires the ad's close event to every registered handler, as the runtime would.
func (a *fakeMiniGameAd) close(ended bool) {
	for _, fn := range a.onClose {
		fn(ended)
	}
}

func (a *fakeMiniGameAd) fail(err error) {
	for _, fn := range a.onError {
		fn(err)
	}
}

// lastShow settles the most recent show promise.
func (a *fakeMiniGameAd) lastShow(err error) { a.shows[len(a.shows)-1](err) }

type fakeMiniGameAdDriver struct {
	ads     map[miniGameAdKey]*fakeMiniGameAd
	created []miniGameAdKey
	err     error
}

func (d *fakeMiniGameAdDriver) CreateAd(kind AdKind, unitID string) (MiniGameAd, error) {
	if d.err != nil {
		return nil, d.err
	}
	key := miniGameAdKey{kind, unitID}
	d.created = append(d.created, key)
	if d.ads == nil {
		d.ads = make(map[miniGameAdKey]*fakeMiniGameAd)
	}
	ad := &fakeMiniGameAd{}
	d.ads[key] = ad
	return ad, nil
}

func newMiniGameAds(t *testing.T, driver MiniGameAdDriver, paused *[]bool) *Ads {
	t.Helper()
	cfg := &AdsConfig{Version: AdsVersion, Placements: []AdPlacement{
		{Name: "revive", Kind: Rewarded, UnitID: "adunit-rv"},
		{Name: "level-end", Kind: Interstitial, UnitID: "adunit-int"},
		{Name: "menu", Kind: Banner, UnitID: "adunit-banner"},
	}}
	return NewAds(AdsOptions{Host: NewMiniGameAdHost(driver), Config: cfg, Hooks: BreakHooks{Pause: func() { *paused = append(*paused, true) }, Resume: func() { *paused = append(*paused, false) }}})
}

func TestMiniGameRewardOnlyOnEndedAndHandlersOnce(t *testing.T) {
	d := &fakeMiniGameAdDriver{}
	var paused []bool
	ads := newMiniGameAds(t, d, &paused)
	var got []AdResult
	record := func(s AdShow) { got = append(got, s.Result) }

	if err := ads.ShowRewarded("revive", record); err != nil {
		t.Fatal(err)
	}
	ad := d.ads[miniGameAdKey{Rewarded, "adunit-rv"}]
	ad.lastShow(nil)
	if len(got) != 0 {
		t.Fatalf("results before close = %v, want none", got)
	}
	ad.close(false)
	ad.close(false)
	if err := ads.ShowRewarded("revive", record); err != nil {
		t.Fatal(err)
	}
	ad.lastShow(nil)
	ad.close(true)
	ad.close(true)

	if len(got) != 2 || got[0] != AdSkipped || got[1] != AdRewarded {
		t.Fatalf("results = %v, want [skipped rewarded]", got)
	}
	if len(d.created) != 1 || len(ad.onClose) != 1 || len(ad.onError) != 1 {
		t.Fatalf("created %d ads with %d close and %d error handlers, want one of each", len(d.created), len(ad.onClose), len(ad.onError))
	}
	if want := []bool{true, false, true, false}; !equalBools(paused, want) {
		t.Fatalf("pause = %v, want %v", paused, want)
	}
}

func TestMiniGameShowRetriesAfterLoad(t *testing.T) {
	d := &fakeMiniGameAdDriver{}
	var paused []bool
	ads := newMiniGameAds(t, d, &paused)
	var got []AdResult
	if err := ads.ShowRewarded("revive", func(s AdShow) { got = append(got, s.Result) }); err != nil {
		t.Fatal(err)
	}
	ad := d.ads[miniGameAdKey{Rewarded, "adunit-rv"}]
	ad.lastShow(&MiniGameAdError{Code: 1003, Message: "not loaded"})
	if len(ad.loads) != 1 {
		t.Fatalf("loads = %d, want 1 after a rejected show", len(ad.loads))
	}
	ad.loads[0](nil)
	if len(ad.shows) != 2 {
		t.Fatalf("shows = %d, want a second show after load", len(ad.shows))
	}
	ad.lastShow(nil)
	ad.close(true)
	if len(got) != 1 || got[0] != AdRewarded {
		t.Fatalf("results = %v, want [rewarded]", got)
	}
}

func TestMiniGameNoFillAndFailedRetry(t *testing.T) {
	for _, tc := range []struct {
		name    string
		loadErr error
		want    AdResult
	}{
		{"no fill", &MiniGameAdError{Code: MiniGameAdNoFillCode, Message: "no ad"}, AdNoFill},
		{"failed", &MiniGameAdError{Code: 1000, Message: "backend"}, AdFailed},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := &fakeMiniGameAdDriver{}
			var paused []bool
			ads := newMiniGameAds(t, d, &paused)
			var got []AdResult
			if err := ads.ShowInterstitial("level-end", func(s AdShow) { got = append(got, s.Result) }); err != nil {
				t.Fatal(err)
			}
			ad := d.ads[miniGameAdKey{Interstitial, "adunit-int"}]
			ad.lastShow(errors.New("show rejected"))
			ad.fail(tc.loadErr)
			ad.loads[0](tc.loadErr)
			if len(got) != 1 || got[0] != tc.want {
				t.Fatalf("results = %v, want [%s]", got, tc.want)
			}
			if len(ad.shows) != 1 {
				t.Fatalf("shows = %d, want no show after a failed load", len(ad.shows))
			}
			if want := []bool{true, false}; !equalBools(paused, want) {
				t.Fatalf("pause = %v, want %v", paused, want)
			}
		})
	}
}

func TestMiniGameStalePromiseCannotRetryOrEndLaterShow(t *testing.T) {
	d := &fakeMiniGameAdDriver{}
	var paused []bool
	ads := newMiniGameAds(t, d, &paused)
	var got []AdResult
	record := func(s AdShow) { got = append(got, s.Result) }

	// The error event ends the first show before its show promise rejects: no load may follow.
	if err := ads.ShowRewarded("revive", record); err != nil {
		t.Fatal(err)
	}
	ad := d.ads[miniGameAdKey{Rewarded, "adunit-rv"}]
	ad.fail(&MiniGameAdError{Code: 1000, Message: "backend"})
	ad.shows[0](errors.New("show rejected"))
	if len(ad.loads) != 0 {
		t.Fatalf("loads = %d, want no retry for a show its error event already ended", len(ad.loads))
	}

	// The second show's retry load is still pending when its error event ends it and a third show starts; the late load must neither end nor retry the third.
	if err := ads.ShowRewarded("revive", record); err != nil {
		t.Fatal(err)
	}
	ad.lastShow(errors.New("show rejected"))
	ad.fail(&MiniGameAdError{Code: 1000, Message: "backend"})
	if err := ads.ShowRewarded("revive", record); err != nil {
		t.Fatal(err)
	}
	third := len(ad.shows)
	ad.loads[0](errors.New("late load rejection"))
	if len(got) != 2 {
		t.Fatalf("results = %v, want the third show still running", got)
	}
	ad.loads[0](nil)
	if len(ad.shows) != third {
		t.Fatalf("shows = %d, want no show from a stale load", len(ad.shows))
	}
	ad.lastShow(nil)
	ad.close(true)
	if want := []AdResult{AdFailed, AdFailed, AdRewarded}; len(got) != len(want) || got[0] != want[0] || got[1] != want[1] || got[2] != want[2] {
		t.Fatalf("results = %v, want %v", got, want)
	}
}

func TestMiniGameBannerShownThenHidden(t *testing.T) {
	d := &fakeMiniGameAdDriver{}
	var paused []bool
	ads := newMiniGameAds(t, d, &paused)
	var got []AdResult
	if err := ads.ShowBanner("menu", func(s AdShow) { got = append(got, s.Result) }); err != nil {
		t.Fatal(err)
	}
	banner := d.ads[miniGameAdKey{Banner, "adunit-banner"}]
	banner.lastShow(nil)
	banner.fail(errors.New("resize"))
	banner.close(false)
	if len(got) != 1 || got[0] != AdShown {
		t.Fatalf("results = %v, want [shown]", got)
	}
	if want := []bool{true, false}; !equalBools(paused, want) {
		t.Fatalf("pause = %v, want %v", paused, want)
	}
	if err := ads.HideBanner("menu"); err != nil {
		t.Fatal(err)
	}
	if banner.hidden != 1 {
		t.Fatalf("hidden = %d, want 1", banner.hidden)
	}
	if err := ads.HideBanner("revive"); !errors.Is(err, ErrAdPlacement) {
		t.Fatalf("HideBanner(rewarded placement) = %v, want ErrAdPlacement", err)
	}
}

func TestMiniGameBannerRejectedShowEndsWithoutLoad(t *testing.T) {
	d := &fakeMiniGameAdDriver{}
	var paused []bool
	ads := newMiniGameAds(t, d, &paused)
	var got []AdResult
	if err := ads.ShowBanner("menu", func(s AdShow) { got = append(got, s.Result) }); err != nil {
		t.Fatal(err)
	}
	banner := d.ads[miniGameAdKey{Banner, "adunit-banner"}]
	banner.lastShow(&MiniGameAdError{Code: MiniGameAdNoFillCode, Message: "no ad"})
	if len(banner.loads) != 0 || len(banner.shows) != 1 {
		t.Fatalf("loads = %d, shows = %d, want no load and no second show for a banner", len(banner.loads), len(banner.shows))
	}
	if len(got) != 1 || got[0] != AdNoFill {
		t.Fatalf("results = %v, want [no_fill]", got)
	}
	if want := []bool{true, false}; !equalBools(paused, want) {
		t.Fatalf("pause = %v, want %v", paused, want)
	}
}

func TestHideBannerUnsupportedHost(t *testing.T) {
	ads := &Ads{Host: &fakeAdHost{}}
	if err := ads.HideBanner("menu"); !errors.Is(err, ErrAdUnsupported) {
		t.Fatalf("HideBanner = %v, want ErrAdUnsupported", err)
	}
}

func TestMiniGameUnavailableWithoutDriver(t *testing.T) {
	var paused []bool
	ads := newMiniGameAds(t, nil, &paused)
	var got []AdResult
	if err := ads.ShowRewarded("revive", func(s AdShow) { got = append(got, s.Result) }); !errors.Is(err, ErrAdUnavailable) {
		t.Fatalf("ShowRewarded = %v, want ErrAdUnavailable", err)
	}
	if len(got) != 1 || got[0] != AdFailed {
		t.Fatalf("results = %v, want [failed]", got)
	}
	if want := []bool{true, false}; !equalBools(paused, want) {
		t.Fatalf("pause = %v, want %v", paused, want)
	}
	if err := NewMiniGameAdHost(nil).Prepare(nil); !errors.Is(err, ErrAdUnavailable) {
		t.Fatalf("Prepare = %v, want ErrAdUnavailable", err)
	}
	if err := NewMiniGameAdHost(nil).HideBanner("adunit-banner"); err != nil {
		t.Fatalf("HideBanner = %v, want nil", err)
	}
}

func TestMiniGamePrepareCreatesEachPlacementOnce(t *testing.T) {
	d := &fakeMiniGameAdDriver{}
	h := NewMiniGameAdHost(d)
	cfg := &AdsConfig{Version: AdsVersion, Placements: []AdPlacement{
		{Name: "revive", Kind: Rewarded, UnitID: "adunit-rv"},
		{Name: "double", Kind: Rewarded, UnitID: "adunit-rv"},
		{Name: "menu", Kind: Banner, UnitID: "adunit-banner"},
	}}
	if err := h.Prepare(cfg); err != nil {
		t.Fatal(err)
	}
	if err := h.Show(Rewarded, "adunit-rv", func(bool, error) {}); err != nil {
		t.Fatal(err)
	}
	if err := h.Show(Rewarded, "adunit-rv", func(bool, error) {}); !errors.Is(err, ErrAdBusy) {
		t.Fatalf("second Show on a showing ad = %v, want ErrAdBusy", err)
	}
	want := []miniGameAdKey{{Rewarded, "adunit-rv"}, {Banner, "adunit-banner"}}
	if len(d.created) != len(want) || d.created[0] != want[0] || d.created[1] != want[1] {
		t.Fatalf("created = %v, want %v", d.created, want)
	}

	failing := NewMiniGameAdHost(&fakeMiniGameAdDriver{err: errors.New("unsupported")})
	if err := failing.Prepare(cfg); err == nil {
		t.Fatal("Prepare with a failing driver = nil, want an error")
	}
	if err := failing.Show(Banner, "adunit-banner", func(bool, error) {}); err == nil {
		t.Fatal("Show with a failing driver = nil, want an error")
	}
}

func TestMiniGameAdErrorNoFill(t *testing.T) {
	if !errors.Is(&MiniGameAdError{Code: MiniGameAdNoFillCode}, ErrAdNoFill) {
		t.Fatal("code 1004 does not match ErrAdNoFill")
	}
	if errors.Is(&MiniGameAdError{Code: 1000}, ErrAdNoFill) {
		t.Fatal("code 1000 matches ErrAdNoFill")
	}
}

func equalBools(a, b []bool) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
