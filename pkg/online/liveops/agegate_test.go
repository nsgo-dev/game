package liveops

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

type ageMem struct {
	mu  sync.Mutex
	v   map[string]string
	err error
}

func (m *ageMem) Get(k string) (string, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	v, ok := m.v[k]
	return v, ok
}

func (m *ageMem) Set(k, v string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.err != nil {
		return m.err
	}
	m.v[k] = v
	return nil
}

func TestAgeGatePersistsAndFailsClosed(t *testing.T) {
	fixed := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	m := &ageMem{v: map[string]string{}}
	g := NewAgeGate(m, "")
	g.SetClock(func() time.Time { return fixed })
	if !g.ChildMode() {
		t.Fatal("unanswered gate must be child mode")
	}
	if !g.NeedsPrompt() {
		t.Fatal("unanswered gate must need prompt")
	}
	if err := g.SetBand(Adult); err != nil {
		t.Fatal(err)
	}
	raw := m.v[DefaultAgeGateKey]
	if !strings.Contains(raw, `"version":1`) || !strings.Contains(raw, `"band":"adult"`) {
		t.Fatalf("unexpected persisted payload: %s", raw)
	}
	// Reload in a fresh AgeGate (simulating restart) and verify deterministic round-trip.
	g2 := NewAgeGate(m, "")
	if g2.ChildMode() {
		t.Fatal("adult band lost after restart")
	}
	if g2.NeedsPrompt() {
		t.Fatal("answered gate should not need prompt")
	}
	rec, ok := g2.Record()
	if !ok || rec.Band != Adult || !rec.AskedAt.Equal(fixed) {
		t.Fatalf("reloaded record = %+v ok=%v, want Adult @ %v", rec, ok, fixed)
	}
	store3 := &ageMem{v: map[string]string{}}
	g3 := NewAgeGateWithOptions(AgeGateOptions{Store: store3, Now: func() time.Time { return rec.AskedAt }})
	if err := g3.SetBand(rec.Band); err != nil {
		t.Fatal(err)
	}
	roundTrip, _ := store3.Get(DefaultAgeGateKey)
	if roundTrip != raw {
		t.Fatalf("round-trip mismatch:\n got: %s\nwant: %s", roundTrip, raw)
	}

	// Corrupt, unknown-field, wrong-version, trailing-token, zero-time and versionless payloads all fail closed.
	badPayloads := []string{
		"garbage",
		`{"band":"adult","asked_at":"2026-11-30T12:00:00Z"}`,                          // missing version
		`{"version":2,"band":"adult","asked_at":"2026-11-30T12:00:00Z"}`,              // unsupported version
		`{"version":1,"band":"adult","asked_at":"2026-11-30T12:00:00Z","dob":"2000"}`, // unknown field
		`{"version":1,"band":"adult","asked_at":"2026-11-30T12:00:00Z"} {}`,           // trailing token
		`{"version":1,"band":"unknown","asked_at":"2026-11-30T12:00:00Z"}`,            // invalid band
		`{"version":1,"band":"adult"}`,                                                // zero asked_at
	}
	for _, payload := range badPayloads {
		m.v[DefaultAgeGateKey] = payload
		cg := NewAgeGate(m, "")
		if !cg.ChildMode() {
			t.Fatalf("payload %s must fail closed to ChildMode", payload)
		}
		if !cg.Corrupt() {
			t.Fatalf("payload %s must report Corrupt() == true", payload)
		}
		if !cg.NeedsPrompt() {
			t.Fatalf("payload %s must report NeedsPrompt() == true", payload)
		}
		if _, ok := cg.Band(); ok {
			t.Fatalf("payload %s must not return a valid Band", payload)
		}
		if m.v[DefaultAgeGateKey] != payload {
			t.Fatalf("corrupt payload %s must not be overwritten on load", payload)
		}
	}

	// Storage write failure must fail closed and never expose an unpersisted Adult band
	// even while store.Set is executing.
	var fg *AgeGate
	observedChildDuringSet := false
	failStore := &callbackAgeStore{
		set: func(string, string) error {
			observedChildDuringSet = fg.ChildMode()
			return errors.New("disk full")
		},
	}
	fg = NewAgeGate(failStore, "")
	if err := fg.SetBand(Adult); err == nil {
		t.Fatal("expected storage write error")
	}
	if !observedChildDuringSet {
		t.Fatal("ChildMode must remain true while SetBand(Adult) is persisting and before it succeeds")
	}
	if !fg.ChildMode() {
		t.Fatal("failed SetBand(Adult) must fail closed in ChildMode")
	}

	// Re-entrant OnChange callbacks reading ChildMode/Band and unsubscribing must not deadlock.
	reent := NewAgeGate(&ageMem{v: map[string]string{}}, "")
	var unsub func()
	var seenBand AgeBand
	var seenChild bool
	unsub = reent.OnChange(func(b AgeBand, child bool) {
		seenBand = b
		seenChild = reent.ChildMode()
		_, _ = reent.Band()
		unsub()
	})
	if err := reent.SetBand(Adult); err != nil {
		t.Fatal(err)
	}
	if seenBand != Adult || seenChild {
		t.Fatalf("re-entrant callback saw band=%q child=%v, want adult/false", seenBand, seenChild)
	}
}

type callbackAgeStore struct {
	get func(string) (string, bool)
	set func(string, string) error
}

func (s *callbackAgeStore) Get(k string) (string, bool) {
	if s.get != nil {
		return s.get(k)
	}
	return "", false
}

func (s *callbackAgeStore) Set(k, v string) error {
	if s.set != nil {
		return s.set(k, v)
	}
	return nil
}

func TestAgeBandsAndBoundaries(t *testing.T) {
	for _, b := range []AgeBand{Under13, Age13To15, Age16To17, Adult} {
		if !b.Valid() {
			t.Fatal(b)
		}
	}
	if AgeBand("other").Valid() {
		t.Fatal("invalid band reported valid")
	}
	if (AgeRecord{Band: Adult, AskedAt: time.Now()}).Band.Child() {
		t.Fatal("adult child")
	}
	if !Under13.Child() || !Age13To15.Child() || !Age16To17.Child() {
		t.Fatal("non-adult bands must report Child() == true")
	}

	ageCases := []struct {
		age  int
		want AgeBand
	}{
		{-1, Under13},
		{0, Under13},
		{12, Under13},
		{13, Age13To15},
		{15, Age13To15},
		{16, Age16To17},
		{17, Age16To17},
		{18, Adult},
		{42, Adult},
	}
	for _, tc := range ageCases {
		if got := AgeBandForAge(tc.age); got != tc.want {
			t.Fatalf("AgeBandForAge(%d) = %q, want %q", tc.age, got, tc.want)
		}
	}

	now := time.Date(2026, 6, 15, 10, 0, 0, 0, time.UTC)
	dobCases := []struct {
		y    int
		m    time.Month
		d    int
		want AgeBand
	}{
		{2013, time.June, 16, Under13},   // turns 13 tomorrow -> 12 -> under13
		{2013, time.June, 15, Age13To15}, // turns 13 today -> 13to15
		{2010, time.June, 16, Age13To15}, // turns 16 tomorrow -> 15 -> 13to15
		{2010, time.June, 15, Age16To17}, // turns 16 today -> 16to17
		{2008, time.June, 16, Age16To17}, // turns 18 tomorrow -> 17 -> 16to17
		{2008, time.June, 15, Adult},     // turns 18 today -> adult
	}
	for _, tc := range dobCases {
		got, err := AgeBandForBirthDate(tc.y, tc.m, tc.d, now)
		if err != nil {
			t.Fatalf("AgeBandForBirthDate(%d-%02d-%02d): %v", tc.y, tc.m, tc.d, err)
		}
		if got != tc.want {
			t.Fatalf("AgeBandForBirthDate(%d-%02d-%02d) = %q, want %q", tc.y, tc.m, tc.d, got, tc.want)
		}
	}

	// Leap-day birthday (2012-02-29): on 2025-02-28 still 12 (under13); on 2025-03-01 turns 13 (13to15).
	if got, err := AgeBandForBirthDate(2012, time.February, 29, time.Date(2025, 2, 28, 0, 0, 0, 0, time.UTC)); err != nil || got != Under13 {
		t.Fatalf("leap day before March 1: got=%q err=%v, want under13", got, err)
	}
	if got, err := AgeBandForBirthDate(2012, time.February, 29, time.Date(2025, 3, 1, 0, 0, 0, 0, time.UTC)); err != nil || got != Age13To15 {
		t.Fatalf("leap day on March 1: got=%q err=%v, want 13to15", got, err)
	}

	// Invalid and future birth dates must be rejected.
	invalidDOBs := [][3]int{
		{1899, 1, 1},
		{2026, 6, 16}, // future
		{2025, 2, 29}, // non-leap year
		{2020, 4, 31},
		{2020, 13, 1},
		{2020, 0, 10},
	}
	for _, tc := range invalidDOBs {
		if _, err := AgeBandForBirthDate(tc[0], time.Month(tc[1]), tc[2], now); !errors.Is(err, ErrInvalidBirthDate) {
			t.Fatalf("AgeBandForBirthDate(%v) err=%v, want ErrInvalidBirthDate", tc, err)
		}
	}

	// SetBirthDate persists only the band and never the birth date.
	m := &ageMem{v: map[string]string{}}
	g := NewAgeGateWithOptions(AgeGateOptions{
		Store: m,
		Now:   func() time.Time { return now },
	})
	band, err := g.SetBirthDate(2013, time.June, 16)
	if err != nil || band != Under13 {
		t.Fatalf("SetBirthDate = %q, %v; want under13", band, err)
	}
	if strings.Contains(m.v[DefaultAgeGateKey], "2013") {
		t.Fatalf("birth year leaked into persisted age record: %s", m.v[DefaultAgeGateKey])
	}
}

func TestAgeGateRegionConsentAgeAndForceChildMode(t *testing.T) {
	fixed := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)

	tests := []struct {
		name     string
		opts     AgeGateOptions
		wantAge  int
		childFor []AgeBand
		adultFor []AgeBand
	}{
		{
			name:     "US COPPA 13",
			opts:     AgeGateOptions{Region: "US"},
			wantAge:  13,
			childFor: []AgeBand{Under13},
			adultFor: []AgeBand{Age13To15, Age16To17, Adult},
		},
		{
			name:     "France GDPR 15 fails closed for 13to15",
			opts:     AgeGateOptions{Region: "fr"},
			wantAge:  15,
			childFor: []AgeBand{Under13, Age13To15},
			adultFor: []AgeBand{Age16To17, Adult},
		},
		{
			name:     "Germany GDPR 16",
			opts:     AgeGateOptions{Region: "DE"},
			wantAge:  16,
			childFor: []AgeBand{Under13, Age13To15},
			adultFor: []AgeBand{Age16To17, Adult},
		},
		{
			name:     "Region override takes precedence",
			opts:     AgeGateOptions{Region: "US", RegionConsentAges: map[string]int{"US": 16}},
			wantAge:  16,
			childFor: []AgeBand{Under13, Age13To15},
			adultFor: []AgeBand{Age16To17, Adult},
		},
		{
			name:     "Unknown region fails closed to 18",
			opts:     AgeGateOptions{Region: "ZZ"},
			wantAge:  18,
			childFor: []AgeBand{Under13, Age13To15, Age16To17},
			adultFor: []AgeBand{Adult},
		},
		{
			name:     "Explicit ConsentAge fallback",
			opts:     AgeGateOptions{ConsentAge: 13},
			wantAge:  13,
			childFor: []AgeBand{Under13},
			adultFor: []AgeBand{Age13To15, Age16To17, Adult},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			opts := tc.opts
			opts.Store = &ageMem{v: map[string]string{}}
			opts.Now = func() time.Time { return fixed }
			g := NewAgeGateWithOptions(opts)
			if g.ConsentAge() != tc.wantAge {
				t.Fatalf("ConsentAge() = %d, want %d", g.ConsentAge(), tc.wantAge)
			}
			for _, b := range tc.childFor {
				if err := g.SetBand(b); err != nil {
					t.Fatal(err)
				}
				if !g.ChildMode() {
					t.Fatalf("band %q must be ChildMode under consentAge=%d", b, tc.wantAge)
				}
			}
			for _, b := range tc.adultFor {
				if err := g.SetBand(b); err != nil {
					t.Fatal(err)
				}
				if g.ChildMode() {
					t.Fatalf("band %q must not be ChildMode under consentAge=%d", b, tc.wantAge)
				}
			}
		})
	}

	// ForceChildMode always keeps ChildMode true even for Adult band, and never requires prompting.
	forced := NewAgeGateWithOptions(AgeGateOptions{
		Store:          &ageMem{v: map[string]string{}},
		Region:         "US",
		ForceChildMode: true,
		Now:            func() time.Time { return fixed },
	})
	if !forced.ForceChildMode() || !forced.ChildMode() || forced.NeedsPrompt() {
		t.Fatalf("forced child mode state unexpected: force=%v child=%v prompt=%v", forced.ForceChildMode(), forced.ChildMode(), forced.NeedsPrompt())
	}
	if err := forced.SetBand(Adult); err != nil {
		t.Fatal(err)
	}
	if !forced.ChildMode() {
		t.Fatal("ForceChildMode must stay true even when Adult is stored")
	}
}

func TestAgeGatePlatformSignalHook(t *testing.T) {
	fixed := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)

	// Range crossing 13 (12..17) must fail closed to under13.
	if b, ok := (PlatformAgeSignal{Available: true, LowerBound: 12, UpperBound: 17, Source: PlatformAgeSignalApple}).AgeBand(); !ok || b != Under13 {
		t.Fatalf("crossing range = (%q, %v), want (under13, true)", b, ok)
	}
	// Open-ended 18+ signal resolves to Adult.
	if b, ok := (PlatformAgeSignal{Available: true, LowerBound: 18, Source: PlatformAgeSignalGooglePlay}).AgeBand(); !ok || b != Adult {
		t.Fatalf("18+ range = (%q, %v), want (adult, true)", b, ok)
	}
	// Unavailable or inverted signals return false.
	if _, ok := (PlatformAgeSignal{Available: false, LowerBound: 18}).AgeBand(); ok {
		t.Fatal("unavailable signal must not resolve")
	}
	if _, ok := (PlatformAgeSignal{Available: true, LowerBound: 18, UpperBound: 12}).AgeBand(); ok {
		t.Fatal("inverted range must not resolve")
	}
	if _, ok := (PlatformAgeSignal{Available: true, LowerBound: 18, UpperBound: -1}).AgeBand(); ok {
		t.Fatal("negative UpperBound must not resolve")
	}

	m := &ageMem{v: map[string]string{}}
	g := NewAgeGateWithOptions(AgeGateOptions{
		Store:  m,
		Region: "DE",
		Now:    func() time.Time { return fixed },
		PlatformSignal: func(ctx context.Context) (PlatformAgeSignal, error) {
			return PlatformAgeSignal{
				Available:  true,
				LowerBound: 13,
				UpperBound: 15,
				Source:     PlatformAgeSignalApple,
			}, nil
		},
	})
	band, ok, err := g.SyncPlatformSignal(context.Background())
	if err != nil || !ok || band != Age13To15 {
		t.Fatalf("SyncPlatformSignal = (%q, %v, %v), want (13to15, true, nil)", band, ok, err)
	}
	if !g.ChildMode() {
		t.Fatal("13to15 in DE (consent age 16) must stay in ChildMode")
	}
	if g.NeedsPrompt() {
		t.Fatal("platform signal already answered the age gate")
	}

	// When platform reports unavailable, SyncPlatformSignal returns ok=false so the game falls back to AgeGateScreen.
	gUnavail := NewAgeGateWithOptions(AgeGateOptions{
		Store: &ageMem{v: map[string]string{}},
		PlatformSignal: func(ctx context.Context) (PlatformAgeSignal, error) {
			return PlatformAgeSignal{Available: false}, nil
		},
	})
	if _, ok, err := gUnavail.SyncPlatformSignal(context.Background()); err != nil || ok || !gUnavail.NeedsPrompt() || !gUnavail.ChildMode() {
		t.Fatalf("unavailable signal must fail closed and need prompt: ok=%v err=%v", ok, err)
	}
}

func TestChildModeGatesConsentAndPurgesAnalytics(t *testing.T) {
	fixed := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	ageStore := &ageMem{v: map[string]string{}}
	consentStore := &ageMem{v: map[string]string{}}

	ageGate := NewAgeGateWithOptions(AgeGateOptions{
		Store:  ageStore,
		Region: "US",
		Now:    func() time.Time { return fixed },
	})
	// Start as OptOut so any failure to enforce child mode would immediately fail open.
	consent := NewConsentWithOptions(ConsentOptions{
		Store:   consentStore,
		Policy:  "2026-11",
		Regime:  OptOut,
		AgeGate: ageGate,
		Now:     func() time.Time { return fixed },
	})
	defer consent.Close()

	// Unanswered age gate -> child mode is ON -> analytics, personalization and marketing are refused even under OptOut.
	for _, p := range []Purpose{AnalyticsPurpose, PersonalizationPurpose, MarketingPurpose} {
		if consent.Allowed(p) {
			t.Fatalf("purpose %q must be refused in child mode under OptOut", p)
		}
		if consent.Choice(p) != DeniedChoice {
			t.Fatalf("Choice(%q) = %v, want DeniedChoice in child mode", p, consent.Choice(p))
		}
		if err := consent.Set(p, GrantedChoice, ConsentSourcePrompt); !errors.Is(err, ErrChildModeRestricted) {
			t.Fatalf("Set(%q, Granted) err=%v, want ErrChildModeRestricted", p, err)
		}
		if consent.RequiresPrompt(p) {
			t.Fatalf("child-restricted purpose %q should not require prompt", p)
		}
	}
	// Crash diagnostics are still configurable in child mode (CrashReporter drops state snapshots separately).
	if err := consent.Set(CrashPurpose, GrantedChoice, ConsentSourcePrompt); err != nil {
		t.Fatalf("CrashPurpose should be allowed to be configured in child mode: %v", err)
	}
	if !consent.Allowed(CrashPurpose) {
		t.Fatal("CrashPurpose should be allowed after explicit grant")
	}

	// Transition to Adult -> analytics can be granted and tracked; switching back to Under13 purges immediately.
	if err := ageGate.SetBand(Adult); err != nil {
		t.Fatal(err)
	}
	if err := consent.Set(AnalyticsPurpose, GrantedChoice, ConsentSourcePrompt); err != nil {
		t.Fatalf("adult analytics grant failed: %v", err)
	}
	var sent, purged atomic.Int32
	prov := &childModeTestProvider{
		onSend:  func(Event) { sent.Add(1) },
		onPurge: func() { purged.Add(1) },
	}
	an := NewAnalyticsWithConsent(consent, AnalyticsPurpose, prov)
	defer an.Close()

	if !an.Track("level_start", nil) || sent.Load() != 1 {
		t.Fatalf("expected adult analytics event to send, sent=%d", sent.Load())
	}

	// Switch back to Under13: Consent refuses analytics immediately and Analytics purges its provider.
	if err := ageGate.SetBand(Under13); err != nil {
		t.Fatal(err)
	}
	if consent.Allowed(AnalyticsPurpose) {
		t.Fatal("previously granted analytics must be refused once child mode turns on")
	}
	if purged.Load() == 0 {
		t.Fatal("switching into child mode did not purge Analytics provider")
	}
	if an.Track("level_end", nil) || sent.Load() != 1 {
		t.Fatalf("event tracked in child mode: sent=%d", sent.Load())
	}
}

type childModeTestProvider struct {
	onSend  func(Event)
	onPurge func()
}

func (p *childModeTestProvider) Send(ev Event) error {
	if p.onSend != nil {
		p.onSend(ev)
	}
	return nil
}
func (p *childModeTestProvider) Flush() error { return nil }
func (p *childModeTestProvider) Purge() error {
	if p.onPurge != nil {
		p.onPurge()
	}
	return nil
}

func TestChildModeGatesBatchProvider(t *testing.T) {
	dir := t.TempDir()
	ageGate := NewAgeGateWithOptions(AgeGateOptions{
		Store:          &ageMem{v: map[string]string{}},
		ForceChildMode: true,
	})
	var sinkCalls atomic.Int32
	bp, err := NewBatchProviderWithOptions(BatchOptions{
		Path:          filepath.Join(dir, "events.jsonl"),
		AgeGate:       ageGate,
		FlushInterval: -1,
		Sink: func([]byte) error {
			sinkCalls.Add(1)
			return nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer bp.Close()

	if err := bp.Send(Event{Name: "level_start"}); !errors.Is(err, ErrChildModeRestricted) {
		t.Fatalf("async BatchProvider.Send in child mode err=%v, want ErrChildModeRestricted", err)
	}
	if err := bp.Flush(); err != nil {
		t.Fatalf("async BatchProvider.Flush in child mode err=%v, want nil", err)
	}
	if sinkCalls.Load() != 0 || bp.Pending() != 0 {
		t.Fatalf("child mode BatchProvider sent=%d pending=%d, want 0/0", sinkCalls.Load(), bp.Pending())
	}
	if bp.InstallID() != "" {
		t.Fatalf("child mode BatchProvider should not allocate an install ID, got %q", bp.InstallID())
	}

	// Transitioning an already-queued BatchProvider into child mode purges its queue and sends nothing.
	dir2 := t.TempDir()
	ageGate2 := NewAgeGateWithOptions(AgeGateOptions{Store: &ageMem{v: map[string]string{}}})
	if err := ageGate2.SetBand(Adult); err != nil {
		t.Fatal(err)
	}
	var sinkCalls2 atomic.Int32
	bp2, err := NewBatchProviderWithOptions(BatchOptions{
		Path:          filepath.Join(dir2, "events.jsonl"),
		AgeGate:       ageGate2,
		FlushInterval: -1,
		Sink: func([]byte) error {
			sinkCalls2.Add(1)
			return nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer bp2.Close()

	if err := bp2.Send(Event{Name: "adult_event"}); err != nil {
		t.Fatal(err)
	}
	if bp2.Pending() != 1 {
		t.Fatalf("pending = %d, want 1", bp2.Pending())
	}
	if err := ageGate2.SetBand(Under13); err != nil {
		t.Fatal(err)
	}
	if bp2.Pending() != 0 {
		t.Fatalf("pending after switching to child mode = %d, want 0", bp2.Pending())
	}
	if err := bp2.Flush(); err != nil {
		t.Fatal(err)
	}
	if sinkCalls2.Load() != 0 {
		t.Fatalf("sinkCalls after switching to child mode = %d, want 0", sinkCalls2.Load())
	}

	// Synchronous NewBatchProvider + SetAgeGate also sends nothing in child mode.
	syncPath := filepath.Join(t.TempDir(), "sync.jsonl")
	var syncCalls int
	sbp, err := NewBatchProvider(syncPath, 1024, func([]byte) error {
		syncCalls++
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	sbp.SetAgeGate(ageGate)
	if err := sbp.Send(Event{Name: "blocked"}); !errors.Is(err, ErrChildModeRestricted) {
		t.Fatalf("sync BatchProvider.Send err=%v, want ErrChildModeRestricted", err)
	}
	if err := sbp.Flush(); err != nil || syncCalls != 0 {
		t.Fatalf("sync Flush err=%v calls=%d", err, syncCalls)
	}
	_ = sbp.Close()
}

func TestChildModeDropsCrashStateSnapshots(t *testing.T) {
	ageGate := NewAgeGateWithOptions(AgeGateOptions{
		Store:          &ageMem{v: map[string]string{}},
		ForceChildMode: true,
	})
	captureCalled := 0
	var got CrashReport
	queueDir := t.TempDir()

	reporter := NewCrashReporter(CrashOptions{
		AgeGate:  ageGate,
		QueueDir: queueDir,
		CaptureState: func() any {
			captureCalled++
			return map[string]any{"playerName": "kid", "coins": 42}
		},
		Reporter: func(r CrashReport) { got = r },
	})

	reporter.RecordStep(16*time.Millisecond, "tick")
	if !reporter.RunSafe(func() { panic("boom") }) {
		t.Fatal("expected panic recovery")
	}
	if captureCalled != 0 {
		t.Fatalf("CaptureState called %d times in child mode, want 0", captureCalled)
	}
	if got.Message != "boom" {
		t.Fatalf("crash report missing panic message: %+v", got)
	}
	if got.State != nil {
		t.Fatalf("CrashReport.State must be nil in child mode, got %#v", got.State)
	}

	// CrashUploader also strips State from any pre-existing queued report when AgeGate is in child mode.
	staleDir := t.TempDir()
	raw, err := json.Marshal(CrashReport{
		Message: "older-crash",
		State:   map[string]any{"secret": "state"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(staleDir, "0001.json"), raw, 0o600); err != nil {
		t.Fatal(err)
	}
	var uploaded []CrashReport
	uploader := CrashUploader{
		QueueDir: staleDir,
		AgeGate:  ageGate,
		Upload: func(r CrashReport) error {
			uploaded = append(uploaded, r)
			return nil
		},
	}
	if err := uploader.Flush(); err != nil {
		t.Fatal(err)
	}
	if len(uploaded) != 1 || uploaded[0].State != nil {
		t.Fatalf("uploaded reports = %+v, want 1 report with nil State", uploaded)
	}

	// Also works automatically when AgeGate is wired only via Consent.
	consent := NewConsentWithOptions(ConsentOptions{
		Store:   &ageMem{v: map[string]string{}},
		Policy:  "v1",
		AgeGate: ageGate,
	})
	defer consent.Close()
	if err := consent.Set(CrashPurpose, GrantedChoice, ConsentSourcePrompt); err != nil {
		t.Fatal(err)
	}
	viaConsentCapture := 0
	var viaConsentReport CrashReport
	rep2 := NewCrashReporter(CrashOptions{
		Consent: consent,
		CaptureState: func() any {
			viaConsentCapture++
			return "should-not-capture"
		},
		Reporter: func(r CrashReport) { viaConsentReport = r },
	})
	rep2.RunSafe(func() { panic("boom2") })
	if viaConsentCapture != 0 || viaConsentReport.State != nil || viaConsentReport.Message != "boom2" {
		t.Fatalf("consent-linked child mode failed to drop state: calls=%d report=%+v", viaConsentCapture, viaConsentReport)
	}
}

func TestChildModeGatesAccountToGuestsWithoutEmail(t *testing.T) {
	var mu sync.Mutex
	var paths []string
	sv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		paths = append(paths, r.URL.Path)
		mu.Unlock()
		switch r.URL.Path {
		case "/v1/guest":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"account": "guest-1",
				"session": "sess-1",
				"token":   "tok-1",
				"expires": time.Now().Add(time.Hour),
			})
		default:
			http.Error(w, "unexpected path "+r.URL.Path, http.StatusForbidden)
		}
	}))
	defer sv.Close()

	ageGate := NewAgeGateWithOptions(AgeGateOptions{
		Store:          &ageMem{v: map[string]string{}},
		ForceChildMode: true,
	})
	acct := NewAccount(AccountOptions{
		URL:        sv.URL,
		Secrets:    &memSecret{v: map[string]string{}},
		SecretsKey: "session",
		AutoGuest:  true,
		AgeGate:    ageGate,
	})

	if !acct.ChildMode() {
		t.Fatal("Account.ChildMode() must be true")
	}
	if err := acct.Register(context.Background(), "kid@example.com", "secret123456"); !errors.Is(err, ErrChildModeRestricted) {
		t.Fatalf("Register in child mode err=%v, want ErrChildModeRestricted", err)
	}
	if err := acct.SignInEmail(context.Background(), "kid@example.com", "secret123456"); !errors.Is(err, ErrChildModeRestricted) {
		t.Fatalf("SignInEmail in child mode err=%v, want ErrChildModeRestricted", err)
	}
	if err := acct.LinkEmail(context.Background(), "kid@example.com", "secret123456"); !errors.Is(err, ErrChildModeRestricted) {
		t.Fatalf("LinkEmail in child mode err=%v, want ErrChildModeRestricted", err)
	}

	// AutoGuest Token and CreateGuest succeed without email.
	tok, err := acct.Token(context.Background())
	if err != nil || tok != "tok-1" {
		t.Fatalf("AutoGuest Token in child mode = (%q, %v), want (tok-1, nil)", tok, err)
	}
	if prof := acct.CurrentProfile(); prof.ID != "guest-1" || prof.Email != "" {
		t.Fatalf("guest profile = %+v, want ID=guest-1 and empty Email", prof)
	}

	mu.Lock()
	defer mu.Unlock()
	for _, p := range paths {
		if p != "/v1/guest" {
			t.Fatalf("unexpected non-guest account endpoint called in child mode: %v", paths)
		}
	}
}

func TestPurchasesBuyAndOpenURLRequireParentalGateInChildMode(t *testing.T) {
	var cx *core.Scope
	var ageGate *AgeGate
	var ledger Ledger
	var buyNoGate, buyFailGate, buyPassGate *Purchases
	var credits int

	app := nsgotest.StartApp(t, func(s *core.Scope) {
		cx = s
		ageGate = NewAgeGateWithOptions(AgeGateOptions{
			Storage: s.Storage(),
			Region:  "US",
		})
		_ = ageGate.SetBand(Under13)

		baseOpts := func(pg ParentalGateFunc) PurchasesOptions {
			return PurchasesOptions{
				Ledger:       &ledger,
				AgeGate:      ageGate,
				ParentalGate: pg,
				Credit:       func(tr core.Transaction) { credits += tr.Quantity },
				Save:         func() error { return nil },
			}
		}
		buyNoGate = NewPurchases(s, baseOpts(nil))
		buyFailGate = NewPurchases(s, baseOpts(func(done func(bool)) { done(false) }))
		buyPassGate = NewPurchases(s, baseOpts(func(done func(bool)) { done(true) }))
	}, nsgotest.Environment(core.Environment{Purchases: true}))

	app.Products = []core.Product{{ID: "coins.100", Type: core.ProductConsumable, Title: "Coins", DisplayPrice: "$0.99"}}

	// 1. Buy refuses without ParentalGate in child mode.
	var r1 BuyResult = -1
	var err1 error
	buyNoGate.Buy("coins.100", 1, func(r BuyResult, e error) { r1, err1 = r, e })
	app.Settle()
	if r1 != BuyFailed || !errors.Is(err1, ErrParentalGateRequired) {
		t.Fatalf("Buy without gate = (%v, %v), want (BuyFailed, ErrParentalGateRequired)", r1, err1)
	}
	// BuyOffer also refuses without ParentalGate in child mode.
	var ro BuyResult = -1
	var erro error
	buyNoGate.BuyOffer("coins.100", nil, func(r BuyResult, e error) { ro, erro = r, e })
	app.Settle()
	if ro != BuyFailed || !errors.Is(erro, ErrParentalGateRequired) {
		t.Fatalf("BuyOffer without gate = (%v, %v), want (BuyFailed, ErrParentalGateRequired)", ro, erro)
	}

	// 2. Buy refuses when ParentalGate fails.
	var r2 BuyResult = -1
	var err2 error
	buyFailGate.Buy("coins.100", 1, func(r BuyResult, e error) { r2, err2 = r, e })
	app.Settle()
	if r2 != BuyFailed || !errors.Is(err2, ErrParentalGateFailed) || credits != 0 {
		t.Fatalf("Buy with failed gate = (%v, %v) credits=%d", r2, err2, credits)
	}

	// 3. Buy succeeds when ParentalGate passes.
	var r3 BuyResult = -1
	var err3 error
	buyPassGate.Buy("coins.100", 1, func(r BuyResult, e error) { r3, err3 = r, e })
	app.Settle()
	if r3 != Bought || err3 != nil || credits != 1 {
		t.Fatalf("Buy with passed gate = (%v, %v) credits=%d, want (Bought, nil, 1)", r3, err3, credits)
	}

	// 4. OpenURL refuses without gate or when gate fails, and opens when gate passes.
	opened := true
	OpenURL(cx, "https://example.com/privacy", ageGate, nil, func(ok bool) { opened = ok })
	app.Settle()
	if opened || len(app.OpenedURLs) != 0 {
		t.Fatalf("OpenURL without gate opened=%v urls=%v", opened, app.OpenedURLs)
	}

	opened = true
	OpenURL(cx, "https://example.com/privacy", ageGate, func(done func(bool)) { done(false) }, func(ok bool) { opened = ok })
	app.Settle()
	if opened || len(app.OpenedURLs) != 0 {
		t.Fatalf("OpenURL with failed gate opened=%v urls=%v", opened, app.OpenedURLs)
	}

	opened = false
	OpenURL(cx, "https://example.com/privacy", ageGate, func(done func(bool)) { done(true) }, func(ok bool) { opened = ok })
	app.Settle()
	if !opened || len(app.OpenedURLs) != 1 || app.OpenedURLs[0] != "https://example.com/privacy" {
		t.Fatalf("OpenURL with passed gate opened=%v urls=%v", opened, app.OpenedURLs)
	}

	// 5. Once the player is an adult, neither Buy nor OpenURL invokes ParentalGate.
	if err := ageGate.SetBand(Adult); err != nil {
		t.Fatal(err)
	}
	var r4 BuyResult = -1
	var err4 error
	buyNoGate.Buy("coins.100", 1, func(r BuyResult, e error) { r4, err4 = r, e })
	app.Settle()
	if r4 != Bought || err4 != nil || credits != 2 {
		t.Fatalf("adult Buy without gate = (%v, %v) credits=%d, want (Bought, nil, 2)", r4, err4, credits)
	}

	opened = false
	OpenURL(cx, "https://example.com/support", ageGate, nil, func(ok bool) { opened = ok })
	app.Settle()
	if !opened || len(app.OpenedURLs) != 2 {
		t.Fatalf("adult OpenURL without gate opened=%v urls=%v", opened, app.OpenedURLs)
	}

	// 6. Disallowed or invalid URL schemes fail closed immediately without invoking ParentalGate.
	if err := ageGate.SetBand(Under13); err != nil {
		t.Fatal(err)
	}
	for _, badURL := range []string{"", "javascript:alert(1)", "file:///etc/passwd", "data:text/html,hi"} {
		gateCalled := false
		opened = true
		OpenURL(cx, badURL, ageGate, func(done func(bool)) {
			gateCalled = true
			done(true)
		}, func(ok bool) { opened = ok })
		app.Settle()
		if gateCalled || opened || len(app.OpenedURLs) != 2 {
			t.Fatalf("OpenURL(%q) gateCalled=%v opened=%v urls=%v, want false/false", badURL, gateCalled, opened, app.OpenedURLs)
		}
	}
}

func TestChildModeClearsAppleSignInEmailAndFullName(t *testing.T) {
	sv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/signin/identity":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"account": "apple-kid-1",
				"session": "sess-apple-1",
				"token":   "tok-apple-1",
				"expires": time.Now().Add(time.Hour),
			})
		case "/v1/refresh":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"account": "apple-kid-1",
				"token":   "svc-tok-1",
				"expires": time.Now().Add(time.Hour),
			})
		case "/v1/link/identity":
			w.WriteHeader(http.StatusOK)
		case "/v1/me":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"account": "apple-kid-1",
				"guest":   false,
			})
		default:
			http.Error(w, "unexpected path "+r.URL.Path, http.StatusNotFound)
		}
	}))
	defer sv.Close()

	var acct *Account
	app := nsgotest.StartApp(t, func(cx *core.Scope) {
		ageGate := NewAgeGateWithOptions(AgeGateOptions{
			Storage: cx.Storage(),
			Region:  "US",
		})
		_ = ageGate.SetBand(Under13)
		acct = NewAccountForScope(cx, AccountOptions{
			URL:     sv.URL,
			AgeGate: ageGate,
		})
	}, nsgotest.Environment(core.Environment{OS: core.OSIOS, SignInWithApple: true, Lifecycle: core.LifecycleActive}))

	var mu sync.Mutex
	var gotReqs []nsgotest.AppleSignInRequest
	app.AppleSignIn = func(req nsgotest.AppleSignInRequest) (core.AppleCredential, error) {
		mu.Lock()
		gotReqs = append(gotReqs, req)
		mu.Unlock()
		return core.AppleCredential{User: "apple-u1", IdentityToken: "id-tok-1"}, nil
	}

	runAsync := func(fn func() error) error {
		done := make(chan error, 1)
		go func() { done <- fn() }()
		for {
			select {
			case err := <-done:
				return err
			default:
				app.Settle()
				time.Sleep(time.Millisecond)
			}
		}
	}

	if err := runAsync(func() error {
		return acct.SignInWithApple(context.Background(), core.AppleSignInOptions{Email: true, FullName: true})
	}); err != nil {
		t.Fatalf("SignInWithApple in child mode: %v", err)
	}
	if err := runAsync(func() error {
		return acct.LinkWithApple(context.Background(), core.AppleSignInOptions{Email: true, FullName: true})
	}); err != nil {
		t.Fatalf("LinkWithApple in child mode: %v", err)
	}

	mu.Lock()
	defer mu.Unlock()
	if len(gotReqs) != 2 {
		t.Fatalf("captured %d Apple sign-in requests, want 2", len(gotReqs))
	}
	for i, req := range gotReqs {
		if req.Email || req.FullName {
			t.Fatalf("request %d retained PII scopes in child mode: %+v", i, req)
		}
	}
}
