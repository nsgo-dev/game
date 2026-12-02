package liveops

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"sync"
	"testing"
	"time"
)

type fakePortal struct {
	mu         sync.Mutex
	events     []string
	reward     bool
	err        error
	blockCh    chan struct{}
	onBreak    func()
	onRewarded func()
	muted      bool
	muteSubs   []func(bool)
	closed     bool
	initCalls  int
	startLoads int
	happytimes int
}

func (f *fakePortal) record(ev string) {
	f.mu.Lock()
	f.events = append(f.events, ev)
	f.mu.Unlock()
}

func (f *fakePortal) snapshotEvents() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.events)
}

func (f *fakePortal) Init(context.Context) error {
	f.mu.Lock()
	f.initCalls++
	f.events = append(f.events, "init")
	f.mu.Unlock()
	return f.err
}

func (f *fakePortal) LoadingStart(context.Context) error {
	f.mu.Lock()
	f.startLoads++
	f.events = append(f.events, "loadingStart")
	f.mu.Unlock()
	return f.err
}

func (f *fakePortal) LoadingFinished(context.Context) error {
	f.record("loading")
	return nil
}

func (f *fakePortal) GameplayStart(context.Context) error {
	f.record("start")
	return nil
}

func (f *fakePortal) GameplayStop(context.Context) error {
	f.record("stop")
	return nil
}

func (f *fakePortal) Happytime(context.Context) error {
	f.mu.Lock()
	f.happytimes++
	f.events = append(f.events, "happytime")
	f.mu.Unlock()
	return f.err
}

func (f *fakePortal) CommercialBreak(ctx context.Context) error {
	f.record("break")
	if f.onBreak != nil {
		f.onBreak()
	}
	if f.blockCh != nil {
		select {
		case <-f.blockCh:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return f.err
}

func (f *fakePortal) RewardedBreak(ctx context.Context) (bool, error) {
	f.record("rewarded")
	if f.onRewarded != nil {
		f.onRewarded()
	}
	if f.blockCh != nil {
		select {
		case <-f.blockCh:
		case <-ctx.Done():
			return false, ctx.Err()
		}
	}
	return f.reward, f.err
}

func (f *fakePortal) AudioMuted() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.muted
}

func (f *fakePortal) OnAudioMuteChange(fn func(bool)) func() {
	f.mu.Lock()
	idx := len(f.muteSubs)
	f.muteSubs = append(f.muteSubs, fn)
	f.mu.Unlock()
	return func() {
		f.mu.Lock()
		f.muteSubs[idx] = nil
		f.mu.Unlock()
	}
}

func (f *fakePortal) setMuted(muted bool) {
	f.mu.Lock()
	f.muted = muted
	subs := slices.Clone(f.muteSubs)
	f.mu.Unlock()
	for _, fn := range subs {
		if fn != nil {
			fn(muted)
		}
	}
}

func (f *fakePortal) Close() error {
	f.mu.Lock()
	f.closed = true
	f.mu.Unlock()
	return nil
}

func TestPortalBreakOrderRewardAndNoop(t *testing.T) {
	var mu sync.Mutex
	var timeline []string
	rec := func(s string) {
		mu.Lock()
		timeline = append(timeline, s)
		mu.Unlock()
	}
	f := &fakePortal{
		reward:     true,
		onBreak:    func() { rec("sdk:break") },
		onRewarded: func() { rec("sdk:rewarded") },
	}
	p := Portal{
		Provider: PortalPoki,
		SDK:      f,
		Hooks: PortalHooks{
			Pause:      func() { rec("pause") },
			Mute:       func() { rec("mute") },
			ResetInput: func() { rec("reset") },
			Unmute:     func() { rec("unmute") },
			Resume:     func() { rec("resume") },
		},
	}
	if err := p.Break(context.Background()); err != nil {
		t.Fatal(err)
	}
	wantBreak := []string{"pause", "mute", "reset", "sdk:break", "unmute", "resume"}
	if !reflect.DeepEqual(timeline, wantBreak) || !reflect.DeepEqual(f.snapshotEvents(), []string{"break"}) {
		t.Fatalf("timeline=%v sdk=%v", timeline, f.snapshotEvents())
	}

	timeline = nil
	granted, err := p.Rewarded(context.Background())
	if err != nil || !granted {
		t.Fatalf("reward=%v err=%v", granted, err)
	}
	wantReward := []string{"pause", "mute", "reset", "sdk:rewarded", "unmute", "resume"}
	if !reflect.DeepEqual(timeline, wantReward) {
		t.Fatalf("rewarded timeline=%v want=%v", timeline, wantReward)
	}

	// False result never grants.
	f.reward = false
	granted, err = p.Rewarded(context.Background())
	if err != nil || granted {
		t.Fatalf("false result: granted=%v err=%v", granted, err)
	}

	// SDK error never grants even if reward flag is true.
	f.reward = true
	f.err = errors.New("ad failed")
	granted, err = p.Rewarded(context.Background())
	if err == nil || granted {
		t.Fatalf("error result: granted=%v err=%v", granted, err)
	}

	// No-op portal does nothing and never grants.
	var no Portal
	if err := no.Break(context.Background()); err != nil {
		t.Fatal(err)
	}
	if g, err := no.Rewarded(context.Background()); err != nil || g {
		t.Fatalf("noop Rewarded = %v, %v; want false, nil", g, err)
	}
}

func TestPortalTimeoutRestoresAndDoesNotGrant(t *testing.T) {
	f := &fakePortal{}
	f.err = context.DeadlineExceeded
	restored := 0
	p := Portal{
		Provider: PortalCrazyGames,
		SDK:      f,
		Timeout:  time.Nanosecond,
		Hooks: PortalHooks{
			Unmute: func() { restored++ },
			Resume: func() { restored++ },
		},
	}
	granted, err := p.Rewarded(context.Background())
	if granted || !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Rewarded = %v, %v; want false, DeadlineExceeded", granted, err)
	}
	if restored != 2 {
		t.Fatalf("restored=%d", restored)
	}
}

type lateGrantPortal struct{ *fakePortal }

func (lateGrantPortal) RewardedBreak(ctx context.Context) (bool, error) {
	<-ctx.Done()
	return true, nil
}

func TestPortalRewardedRefusesAGrantAfterTimeout(t *testing.T) {
	p := Portal{Provider: PortalCrazyGames, SDK: lateGrantPortal{&fakePortal{}}, Timeout: time.Millisecond}
	granted, err := p.Rewarded(context.Background())
	if granted || !errors.Is(err, ErrPortalTimeout) {
		t.Fatalf("Rewarded = %v, %v; want false, ErrPortalTimeout", granted, err)
	}
}

type hungPortal struct {
	*fakePortal
	release chan struct{}
}

func (h hungPortal) CommercialBreak(context.Context) error {
	<-h.release
	return nil
}

func (h hungPortal) RewardedBreak(context.Context) (bool, error) {
	<-h.release
	return true, nil
}

func TestPortalRecoversFromHungSDKIgnoringContext(t *testing.T) {
	rel := make(chan struct{})
	defer close(rel)

	var events []string
	p := Portal{
		Provider: PortalPoki,
		SDK:      hungPortal{fakePortal: &fakePortal{}, release: rel},
		Timeout:  15 * time.Millisecond,
		Hooks: PortalHooks{
			Pause:      func() { events = append(events, "pause") },
			Mute:       func() { events = append(events, "mute") },
			ResetInput: func() { events = append(events, "reset") },
			Unmute:     func() { events = append(events, "unmute") },
			Resume:     func() { events = append(events, "resume") },
		},
	}
	if err := p.Break(context.Background()); !errors.Is(err, ErrPortalTimeout) {
		t.Fatalf("hung Break err = %v, want ErrPortalTimeout", err)
	}
	if want := []string{"pause", "mute", "reset", "unmute", "resume"}; !slices.Equal(events, want) {
		t.Fatalf("events = %v, want %v", events, want)
	}

	events = nil
	granted, err := p.Rewarded(context.Background())
	if granted || !errors.Is(err, ErrPortalTimeout) {
		t.Fatalf("hung Rewarded = %v, %v; want false, ErrPortalTimeout", granted, err)
	}
	if want := []string{"pause", "mute", "reset", "unmute", "resume"}; !slices.Equal(events, want) {
		t.Fatalf("events = %v, want %v", events, want)
	}
}

func TestPortalRejectsOverlappingBreaks(t *testing.T) {
	started := make(chan struct{})
	unblock := make(chan struct{})
	f := &fakePortal{
		reward:  true,
		blockCh: unblock,
		onBreak: func() { close(started) },
	}
	var (
		mu      sync.Mutex
		pauses  int
		resumes int
	)
	p := &Portal{
		Provider: PortalPoki,
		SDK:      f,
		Timeout:  time.Second,
		Hooks: PortalHooks{
			Pause:  func() { mu.Lock(); pauses++; mu.Unlock() },
			Resume: func() { mu.Lock(); resumes++; mu.Unlock() },
		},
	}

	firstDone := make(chan error, 1)
	go func() {
		firstDone <- p.Break(context.Background())
	}()
	<-started

	// Second concurrent Break and Rewarded must fail fast with ErrPortalBusy
	// without touching pause/resume hooks.
	if err := p.Break(context.Background()); !errors.Is(err, ErrPortalBusy) {
		t.Fatalf("overlapping Break = %v, want ErrPortalBusy", err)
	}
	if granted, err := p.Rewarded(context.Background()); granted || !errors.Is(err, ErrPortalBusy) {
		t.Fatalf("overlapping Rewarded = %v, %v; want false, ErrPortalBusy", granted, err)
	}

	close(unblock)
	if err := <-firstDone; err != nil {
		t.Fatalf("first Break = %v", err)
	}

	mu.Lock()
	gotPauses, gotResumes := pauses, resumes
	mu.Unlock()
	if gotPauses != 1 || gotResumes != 1 {
		t.Fatalf("pauses=%d resumes=%d, want 1/1", gotPauses, gotResumes)
	}
}

func TestPortalProviderParsingAndHostDetection(t *testing.T) {
	for _, tc := range []struct {
		in   string
		want PortalProvider
	}{
		{"", PortalNone},
		{"none", PortalNone},
		{"NONE", PortalNone},
		{"poki", PortalPoki},
		{"Poki", PortalPoki},
		{"crazygames", PortalCrazyGames},
		{" CrazyGames ", PortalCrazyGames},
	} {
		got, err := ParsePortalProvider(tc.in)
		if err != nil || got != tc.want {
			t.Errorf("ParsePortalProvider(%q) = %v, %v; want %v, nil", tc.in, got, err, tc.want)
		}
	}
	if _, err := ParsePortalProvider("itch"); err == nil {
		t.Fatal("expected error for unknown provider")
	}

	if PortalNone.String() != "none" || PortalPoki.String() != "poki" || PortalCrazyGames.String() != "crazygames" {
		t.Fatalf("String() = %q %q %q", PortalNone.String(), PortalPoki.String(), PortalCrazyGames.String())
	}

	for _, tc := range []struct {
		host string
		want PortalProvider
	}{
		{"poki.com", PortalPoki},
		{"games.poki.com", PortalPoki},
		{"https://abcd.poki-gdn.com/game/index.html", PortalPoki},
		{"game.poki-user-content.com:443", PortalPoki},
		{"crazygames.com", PortalCrazyGames},
		{"www.crazygames.com", PortalCrazyGames},
		{"https://games.crazygames-gameframe.com/play", PortalCrazyGames},
		{"www.1001juegos.com", PortalCrazyGames},
		{"localhost:8080", PortalNone},
		{"itch.io", PortalNone},
		{"notpoki.com", PortalNone},
		{"notcrazygames.com", PortalNone},
		{"", PortalNone},
	} {
		if got := DetectPortalProvider(tc.host); got != tc.want {
			t.Errorf("DetectPortalProvider(%q) = %v, want %v", tc.host, got, tc.want)
		}
	}

	// Iframe referrer and injected global fallbacks.
	if got := detectPortalFromPage("cdn.example.com", "https://poki.com/en/g/caverun", false, false); got != PortalPoki {
		t.Fatalf("referrer detection = %v, want Poki", got)
	}
	if got := detectPortalFromPage("localhost", "", false, true); got != PortalCrazyGames {
		t.Fatalf("global fallback = %v, want CrazyGames", got)
	}
}

func TestNewPortalDegradesToNoopOffWeb(t *testing.T) {
	for _, cfg := range []string{"", "none", "auto", "poki", "crazygames"} {
		p, err := NewPortal(nil, PortalOptions{Config: cfg})
		if err != nil {
			t.Fatalf("NewPortal(%q): %v", cfg, err)
		}
		if p.Provider != PortalNone {
			t.Fatalf("NewPortal(%q).Provider = %v off-web, want PortalNone", cfg, p.Provider)
		}
		if err := p.Break(context.Background()); err != nil {
			t.Fatalf("Break(%q): %v", cfg, err)
		}
		if g, err := p.Rewarded(context.Background()); err != nil || g {
			t.Fatalf("Rewarded(%q) = %v, %v; want false, nil", cfg, g, err)
		}
		_ = p.Close()
	}

	if _, err := NewPortal(nil, PortalOptions{Config: "invalid"}); err == nil {
		t.Fatal("expected error for invalid portal config")
	}
}

func TestPortalOptionalExtensionsAndMuteAudioWithoutScope(t *testing.T) {
	f := &fakePortal{muted: true}
	var mu sync.Mutex
	var muteEvents []string
	p, err := NewPortal(nil, PortalOptions{
		Provider: PortalCrazyGames,
		SDK:      f,
		Hooks: PortalHooks{
			Mute:   func() { mu.Lock(); muteEvents = append(muteEvents, "mute"); mu.Unlock() },
			Unmute: func() { mu.Lock(); muteEvents = append(muteEvents, "unmute"); mu.Unlock() },
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !p.AudioMuted() {
		t.Fatal("expected initial AudioMuted() == true")
	}
	if err := p.Init(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := p.LoadingStart(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := p.LoadingFinished(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := p.Happytime(context.Background()); err != nil {
		t.Fatal(err)
	}
	f.setMuted(false)
	if p.AudioMuted() {
		t.Fatal("expected AudioMuted() == false after unmute")
	}
	if err := p.Close(); err != nil {
		t.Fatal(err)
	}
	if !f.closed {
		t.Fatal("expected SDK.Close() to be called")
	}
	mu.Lock()
	gotMute := slices.Clone(muteEvents)
	mu.Unlock()
	if !slices.Equal(gotMute, []string{"mute", "unmute"}) {
		t.Fatalf("muteEvents = %v, want [mute unmute]", gotMute)
	}
	if p.AudioMuted() {
		t.Fatal("expected AudioMuted() == false after Close()")
	}
}

func TestPortalScriptURLValidation(t *testing.T) {
	valid := []string{
		"",
		"https://game-cdn.poki.com/scripts/v2/poki-sdk.js",
		"http://localhost:8080/poki-sdk.js",
		"http://127.0.0.1:8080/poki-sdk.js",
		"http://[::1]:8080/poki-sdk.js",
		"sdk/local-stub.js",
	}
	for _, u := range valid {
		p, err := NewPortal(nil, PortalOptions{
			Provider:  PortalPoki,
			ScriptURL: u,
			SDK:       &fakePortal{},
		})
		if err != nil {
			t.Errorf("NewPortal(ScriptURL=%q) failed: %v", u, err)
			continue
		}
		_ = p.Close()
	}

	invalid := []string{
		"javascript:alert(1)",
		"JAVASCRIPT:alert(1)",
		"data:text/javascript,alert(1)",
		"file:///etc/passwd",
		"http://evil.example/sdk.js",
		"//evil.example/sdk.js",
		"https:///sdk.js",
		"https://:8080/sdk.js",
		"https://user:pass@example.com/sdk.js",
		"https://example.com/sdk\n.js",
		"https://example.com/sdk .js",
		`sdk\poki.js`,
	}
	for _, u := range invalid {
		if _, err := NewPortal(nil, PortalOptions{
			Provider:  PortalPoki,
			ScriptURL: u,
			SDK:       &fakePortal{},
		}); err == nil {
			t.Errorf("NewPortal(ScriptURL=%q) unexpectedly succeeded", u)
		}
	}
}

func TestPortalRewardedLateCallbackAfterTimeoutNeverGrants(t *testing.T) {
	release := make(chan struct{})
	sdk := &hungRewardedPortalSDK{release: release}
	p, err := NewPortal(nil, PortalOptions{
		Provider: PortalPoki,
		SDK:      sdk,
		Timeout:  25 * time.Millisecond,
	})
	if err != nil {
		t.Fatalf("NewPortal: %v", err)
	}
	defer func() { _ = p.Close() }()

	var (
		mu      sync.Mutex
		calls   int
		granted bool
		gotErr  error
		doneCh  = make(chan struct{}, 2)
	)
	p.RewardedAsync(nil, func(g bool, err error) {
		mu.Lock()
		calls++
		granted = g
		gotErr = err
		mu.Unlock()
		doneCh <- struct{}{}
	})
	select {
	case <-doneCh:
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for RewardedAsync timeout")
	}

	// Now let the hung SDK return (true, nil) AFTER timeout; it must never
	// invoke done a second time or grant a reward.
	close(release)
	time.Sleep(30 * time.Millisecond)

	mu.Lock()
	defer mu.Unlock()
	if calls != 1 {
		t.Fatalf("done calls = %d, want 1", calls)
	}
	if granted {
		t.Fatal("late SDK resolution granted reward after timeout")
	}
	if !errors.Is(gotErr, ErrPortalTimeout) {
		t.Fatalf("gotErr = %v, want ErrPortalTimeout", gotErr)
	}
}

type hungRewardedPortalSDK struct {
	release chan struct{}
}

func (*hungRewardedPortalSDK) LoadingFinished(context.Context) error { return nil }
func (*hungRewardedPortalSDK) GameplayStart(context.Context) error   { return nil }
func (*hungRewardedPortalSDK) GameplayStop(context.Context) error    { return nil }
func (*hungRewardedPortalSDK) CommercialBreak(context.Context) error { return nil }
func (h *hungRewardedPortalSDK) RewardedBreak(context.Context) (bool, error) {
	// Intentionally ignores ctx.Done() and resolves true later.
	<-h.release
	return true, nil
}

func TestPortalCloseDuringInFlightBreakReleasesOnce(t *testing.T) {
	release := make(chan struct{})
	sdk := &hungRewardedPortalSDK{release: release}

	var (
		mu      sync.Mutex
		pauses  int
		resumes int
		mutes   int
		unmutes int
	)
	p, err := NewPortal(nil, PortalOptions{
		Provider: PortalPoki,
		SDK:      sdk,
		Timeout:  time.Second,
		Hooks: PortalHooks{
			Pause:  func() { mu.Lock(); pauses++; mu.Unlock() },
			Resume: func() { mu.Lock(); resumes++; mu.Unlock() },
			Mute:   func() { mu.Lock(); mutes++; mu.Unlock() },
			Unmute: func() { mu.Lock(); unmutes++; mu.Unlock() },
		},
	})
	if err != nil {
		t.Fatalf("NewPortal: %v", err)
	}

	p.RewardedAsync(nil, func(bool, error) {})
	if err := p.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if err := p.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}
	close(release)
	time.Sleep(30 * time.Millisecond)

	mu.Lock()
	defer mu.Unlock()
	if pauses != 1 || resumes != 1 || mutes != 1 || unmutes != 1 {
		t.Fatalf("hook counts = pause:%d resume:%d mute:%d unmute:%d, want all 1", pauses, resumes, mutes, unmutes)
	}
}
