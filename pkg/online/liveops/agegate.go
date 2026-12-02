package liveops

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/nsgo-dev/nsgo/core"
)

// DefaultAgeGateKey is the storage key used by AgeGate when no key is provided.
const DefaultAgeGateKey = "age_gate"

// AgeRecordVersion is the schema version stored in the JSON age-gate record.
const AgeRecordVersion = 1

// DefaultConsentAge is the US COPPA / UK baseline digital-consent age (13).
const DefaultConsentAge = 13

// DefaultMinorAge is the conservative age threshold (18, requiring Adult) used when no
// explicit ConsentAge or known Region is configured.
const DefaultMinorAge = 18

// Sentinel errors returned by age-gate, child-mode and parental-gate checks.
var (
	// ErrInvalidAgeBand is returned when an unknown AgeBand value is passed to SetBand.
	ErrInvalidAgeBand = errors.New("liveops: invalid age band")
	// ErrInvalidBirthDate is returned when SetBirthDate or AgeBandForBirthDate receives an impossible or future date.
	ErrInvalidBirthDate = errors.New("liveops: invalid birth date")
	// ErrChildModeRestricted is returned when a feature (such as analytics, email account registration
	// or granting restricted consent purposes) is refused because child mode is active.
	ErrChildModeRestricted = errors.New("liveops: restricted in child mode")
	// ErrParentalGateRequired is returned by Purchases.Buy and Purchases.BuyOffer when child mode is active
	// and no ParentalGate callback is configured.
	ErrParentalGateRequired = errors.New("liveops: parental gate required in child mode")
	// ErrParentalGateFailed is returned by Purchases.Buy and Purchases.BuyOffer when the parental gate
	// challenge is cancelled or failed.
	ErrParentalGateFailed = errors.New("liveops: parental gate failed")
)

// AgeBand is the age group a player declares to an AgeGate; it never records a date of birth.
type AgeBand string

const (
	Under13   AgeBand = "under13"
	Age13To15 AgeBand = "13to15"
	Age16To17 AgeBand = "16to17"
	Adult     AgeBand = "adult"
)

// Valid reports whether b is one of the declared bands.
func (b AgeBand) Valid() bool {
	switch b {
	case Under13, Age13To15, Age16To17, Adult:
		return true
	}
	return false
}

// Child reports whether b is any band but Adult.
func (b AgeBand) Child() bool { return b != Adult }

// MinAge returns the inclusive lower bound age in years for b (0, 13, 16, or 18),
// or 0 for an invalid band so comparisons fail closed.
func (b AgeBand) MinAge() int {
	switch b {
	case Age13To15:
		return 13
	case Age16To17:
		return 16
	case Adult:
		return 18
	default:
		return 0
	}
}

// BelowConsentAge reports whether a player in band b may be younger than consentAge.
// Because AgeGate stores only the band and never the exact birth date, any band whose
// minimum age is below consentAge fails closed and returns true (for example, Age13To15
// returns true when consentAge is 14, 15, or 16).
func (b AgeBand) BelowConsentAge(consentAge int) bool {
	if !b.Valid() {
		return true
	}
	if consentAge <= 0 {
		consentAge = DefaultMinorAge
	}
	return b.MinAge() < consentAge
}

// AgeBandForAge maps an age in whole years to its AgeBand. Negative ages fail closed to Under13.
func AgeBandForAge(age int) AgeBand {
	switch {
	case age < 13:
		return Under13
	case age <= 15:
		return Age13To15
	case age <= 17:
		return Age16To17
	default:
		return Adult
	}
}

// AgeBandForBirthDate computes the AgeBand for a calendar date of birth as of now without
// retaining the date of birth. Dates before 1900, impossible calendar dates (such as Feb 30),
// and dates in the future relative to now return ErrInvalidBirthDate.
func AgeBandForBirthDate(year int, month time.Month, day int, now time.Time) (AgeBand, error) {
	if year < 1900 || month < time.January || month > time.December || day < 1 || day > 31 {
		return "", ErrInvalidBirthDate
	}
	dob := time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
	if dob.Year() != year || dob.Month() != month || dob.Day() != day {
		return "", ErrInvalidBirthDate
	}
	if now.IsZero() {
		now = time.Now().UTC()
	} else {
		now = now.UTC()
	}
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	if dob.After(today) {
		return "", ErrInvalidBirthDate
	}
	age := today.Year() - year
	if today.Month() < month || (today.Month() == month && today.Day() < day) {
		age--
	}
	return AgeBandForAge(age), nil
}

// defaultRegionConsentAges holds standard statutory digital-consent ages by ISO 3166-1 alpha-2 code:
// COPPA (US 13), GDPR Article 8 member states (13–16), UK, EEA, and major game markets.
var defaultRegionConsentAges = map[string]int{
	"AT": 14, // Austria
	"AU": 13, // Australia
	"BE": 13, // Belgium
	"BG": 14, // Bulgaria
	"BR": 16, // Brazil (LGPD / ECA)
	"CA": 13, // Canada
	"CH": 16, // Switzerland
	"CY": 14, // Cyprus
	"CZ": 15, // Czechia
	"DE": 16, // Germany
	"DK": 13, // Denmark
	"EE": 13, // Estonia
	"ES": 14, // Spain
	"FI": 13, // Finland
	"FR": 15, // France
	"GB": 13, // United Kingdom
	"GR": 15, // Greece
	"HR": 16, // Croatia
	"HU": 16, // Hungary
	"IE": 16, // Ireland
	"IS": 13, // Iceland
	"IT": 14, // Italy
	"JP": 16, // Japan
	"KR": 14, // South Korea
	"LI": 16, // Liechtenstein
	"LT": 14, // Lithuania
	"LU": 16, // Luxembourg
	"LV": 13, // Latvia
	"MT": 13, // Malta
	"NL": 16, // Netherlands
	"NO": 13, // Norway
	"NZ": 13, // New Zealand
	"PL": 16, // Poland
	"PT": 13, // Portugal
	"RO": 16, // Romania
	"SE": 13, // Sweden
	"SI": 15, // Slovenia
	"SK": 16, // Slovakia
	"US": 13, // United States (COPPA)
}

// DefaultRegionConsentAges returns a copy of the built-in ISO 3166-1 alpha-2 regional
// digital-consent ages (13 for COPPA/UK, 13–16 across GDPR Article 8 member states).
func DefaultRegionConsentAges() map[string]int {
	out := make(map[string]int, len(defaultRegionConsentAges))
	for k, v := range defaultRegionConsentAges {
		out[k] = v
	}
	return out
}

// ConsentAgeForRegion returns the digital-consent age for an ISO 3166-1 alpha-2 region code
// (case-insensitive), consulting overrides first and DefaultRegionConsentAges next.
// Unknown or empty regions fail closed to DefaultMinorAge (18).
func ConsentAgeForRegion(region string, overrides map[string]int) int {
	code := strings.ToUpper(strings.TrimSpace(region))
	if code == "" {
		return DefaultMinorAge
	}
	for k, v := range overrides {
		if strings.ToUpper(strings.TrimSpace(k)) == code && v > 0 {
			return v
		}
	}
	if age, ok := defaultRegionConsentAges[code]; ok {
		return age
	}
	return DefaultMinorAge
}

// PlatformAgeSignalSource identifies the OS or store API that produced a PlatformAgeSignal.
type PlatformAgeSignalSource string

const (
	PlatformAgeSignalNone       PlatformAgeSignalSource = ""
	PlatformAgeSignalApple      PlatformAgeSignalSource = "apple_declared_age_range"
	PlatformAgeSignalGooglePlay PlatformAgeSignalSource = "google_play_age_signals"
	PlatformAgeSignalCustom     PlatformAgeSignalSource = "custom"
)

// PlatformAgeSignal carries an age range reported by a platform API (such as Apple's Declared
// Age Range or Google Play's Age Signals) once NSGo exposes one.
type PlatformAgeSignal struct {
	// Available reports whether the platform returned an age signal for this player.
	Available bool
	// Band, when non-empty and valid, is used directly.
	Band AgeBand
	// LowerBound and UpperBound specify an inclusive numeric age range (for example 13..15,
	// or 18..0 for 18+) when Band is empty. To fail closed, LowerBound determines the AgeBand.
	LowerBound int
	UpperBound int
	// Source identifies the platform API that produced this signal.
	Source PlatformAgeSignalSource
}

// AgeBand resolves the conservative AgeBand represented by s, or ("", false) when unavailable
// or invalid. Ranges that span a band boundary fail closed to the lower bound's band.
func (s PlatformAgeSignal) AgeBand() (AgeBand, bool) {
	if !s.Available {
		return "", false
	}
	if s.Band != "" {
		if s.Band.Valid() {
			return s.Band, true
		}
		return "", false
	}
	if s.LowerBound < 0 || s.UpperBound < 0 || (s.UpperBound > 0 && s.UpperBound < s.LowerBound) {
		return "", false
	}
	if s.LowerBound == 0 && s.UpperBound == 0 {
		return "", false
	}
	return AgeBandForAge(s.LowerBound), true
}

// ParentalGateFunc presents a parental challenge (such as gameui.ParentalGate.Ask) and invokes
// done once with true when an adult passes or false when cancelled or failed.
type ParentalGateFunc func(done func(passed bool))

// AgeRecord is the only data AgeGate exposes for persistence. It contains no date of birth.
type AgeRecord struct {
	Band    AgeBand   `json:"band"`
	AskedAt time.Time `json:"asked_at"`
}

type ageGateEnvelope struct {
	Version int       `json:"version"`
	Band    AgeBand   `json:"band"`
	AskedAt time.Time `json:"asked_at"`
}

// AgeStorage is the key-value storage an AgeGate keeps its AgeRecord in, such as core.Storage
// adapted via CoreAgeStorage.
type AgeStorage interface {
	Get(string) (string, bool)
	Set(string, string) error
}

type coreAgeStorage struct {
	store core.Storage
}

func (s coreAgeStorage) Get(k string) (string, bool) { return s.store.GetItem(k) }
func (s coreAgeStorage) Set(k, v string) error       { return s.store.SetItem(k, v) }

// CoreAgeStorage adapts a core.Storage to AgeStorage. It returns nil for a zero core.Storage.
func CoreAgeStorage(store core.Storage) AgeStorage {
	if store == (core.Storage{}) {
		return nil
	}
	return coreAgeStorage{store: store}
}

// AgeGateOptions configures an AgeGate created by NewAgeGateWithOptions.
type AgeGateOptions struct {
	// Storage persists the versioned JSON age record in NSGo's core.Storage.
	// Ignored when Store is non-nil.
	Storage core.Storage
	// Store is an optional custom key-value text storage adapter. Takes precedence over Storage.
	Store AgeStorage
	// Key is the storage key under which the age record is saved (DefaultAgeGateKey when empty).
	Key string
	// ConsentAge sets the minimum digital-consent age (for example 13 under COPPA, or 13–16 under
	// GDPR Article 8). When 0 and Region does not match an entry, AgeGate requires Adult (18).
	ConsentAge int
	// Region is an optional ISO 3166-1 alpha-2 country/region code (for example "US", "DE", "FR")
	// resolved against RegionConsentAges and DefaultRegionConsentAges().
	Region string
	// RegionConsentAges optionally overrides or extends DefaultRegionConsentAges().
	RegionConsentAges map[string]int
	// ForceChildMode forces ChildMode to always return true (for apps in Apple's Kids category or
	// Google Play's Families program), regardless of any stored band or platform signal.
	ForceChildMode bool
	// PlatformSignal is an optional hook that queries a platform age signal (such as Apple's
	// Declared Age Range or Google Play's Age Signals) once NSGo exposes one.
	PlatformSignal func(ctx context.Context) (PlatformAgeSignal, error)
	// Now provides the clock for AgeRecord.AskedAt and SetBirthDate; time.Now is used when nil.
	Now func() time.Time
}

type ageChangeListener struct {
	id uint64
	fn func(AgeBand, bool)
}

// AgeGate asks a player's age band once and remembers it as versioned JSON text containing only
// the band and asked-at timestamp, failing closed: until a valid band at or above the configured
// digital-consent age is stored (or whenever ForceChildMode is set or stored data is unreadable),
// ChildMode reports true.
type AgeGate struct {
	mu             sync.Mutex
	storage        AgeStorage
	coreBacked     bool
	key            string
	consentAge     int
	forceChildMode bool
	platformSignal func(ctx context.Context) (PlatformAgeSignal, error)
	now            func() time.Time
	record         AgeRecord
	loaded         bool
	corrupt        bool
	lastRaw        string
	hasLastRaw     bool
	nextSubID      uint64
	listeners      []ageChangeListener
}

// NewAgeGate returns a gate that stores its record in storage under key ("age_gate" when empty),
// loading a valid record saved before and requiring Adult for ChildMode to become false.
func NewAgeGate(storage AgeStorage, key string) *AgeGate {
	return NewAgeGateWithOptions(AgeGateOptions{
		Store: storage,
		Key:   key,
	})
}

// NewAgeGateWithOptions returns an AgeGate configured by opts, loading any valid versioned JSON
// record from storage and failing closed on missing or corrupt records.
func NewAgeGateWithOptions(opts AgeGateOptions) *AgeGate {
	store := opts.Store
	if store == nil {
		store = CoreAgeStorage(opts.Storage)
	}
	key := opts.Key
	if key == "" {
		key = DefaultAgeGateKey
	}
	consentAge := resolveConsentAge(opts.Region, opts.RegionConsentAges, opts.ConsentAge)
	nowFn := opts.Now
	if nowFn == nil {
		nowFn = time.Now
	}
	_, coreBacked := store.(coreAgeStorage)
	g := &AgeGate{
		storage:        store,
		coreBacked:     coreBacked,
		key:            key,
		consentAge:     consentAge,
		forceChildMode: opts.ForceChildMode,
		platformSignal: opts.PlatformSignal,
		now:            nowFn,
	}
	g.loadFromStoreLocked()
	return g
}

func resolveConsentAge(region string, overrides map[string]int, fallback int) int {
	code := strings.ToUpper(strings.TrimSpace(region))
	if code != "" {
		for k, v := range overrides {
			if strings.ToUpper(strings.TrimSpace(k)) == code && v > 0 {
				return v
			}
		}
		if age, ok := defaultRegionConsentAges[code]; ok {
			return age
		}
	}
	if fallback > 0 {
		return fallback
	}
	return DefaultMinorAge
}

func (g *AgeGate) nowUTC() time.Time {
	if g.now != nil {
		return g.now().UTC()
	}
	return time.Now().UTC()
}

// SetClock sets the clock function used for AgeRecord.AskedAt and SetBirthDate; time.Now is used when nil.
func (g *AgeGate) SetClock(now func() time.Time) {
	if g == nil {
		return
	}
	g.mu.Lock()
	if now == nil {
		g.now = time.Now
	} else {
		g.now = now
	}
	g.mu.Unlock()
}

func (g *AgeGate) syncFromStoreLocked() {
	// core.Storage touches the single-goroutine NSGo reactive runtime on GetItem, so
	// read methods that may run on background goroutines (such as Account or BatchProvider)
	// must read the mutex-protected cached state populated at construction and SetBand.
	if g.storage == nil || g.coreBacked {
		return
	}
	g.loadFromStoreLocked()
}

func (g *AgeGate) loadFromStoreLocked() {
	if g.storage == nil {
		return
	}
	raw, ok := g.storage.Get(g.key)
	if ok == g.hasLastRaw && (!ok || raw == g.lastRaw) {
		return
	}
	g.lastRaw = raw
	g.hasLastRaw = ok
	g.record = AgeRecord{}
	g.loaded = false
	g.corrupt = false
	if !ok {
		return
	}
	rec, err := decodeAgeRecord(raw)
	if err != nil {
		g.corrupt = true
		return
	}
	g.record = rec
	g.loaded = true
}

func decodeAgeRecord(raw string) (AgeRecord, error) {
	dec := json.NewDecoder(strings.NewReader(raw))
	dec.DisallowUnknownFields()
	var env ageGateEnvelope
	if err := dec.Decode(&env); err != nil {
		return AgeRecord{}, err
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		return AgeRecord{}, errors.New("liveops: trailing data in age record")
	}
	if env.Version != AgeRecordVersion {
		return AgeRecord{}, errors.New("liveops: unsupported age record version")
	}
	if !env.Band.Valid() || env.AskedAt.IsZero() {
		return AgeRecord{}, errors.New("liveops: invalid age record")
	}
	return AgeRecord{
		Band:    env.Band,
		AskedAt: env.AskedAt.UTC(),
	}, nil
}

func encodeAgeRecord(r AgeRecord) (string, error) {
	raw, err := json.Marshal(ageGateEnvelope{
		Version: AgeRecordVersion,
		Band:    r.Band,
		AskedAt: r.AskedAt.UTC(),
	})
	if err != nil {
		return "", err
	}
	return string(raw), nil
}

// Band returns the stored age band, and false when the player has not answered yet or the stored
// record is corrupt.
func (g *AgeGate) Band() (AgeBand, bool) {
	if g == nil {
		return "", false
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	g.syncFromStoreLocked()
	if !g.loaded || g.corrupt {
		return "", false
	}
	return g.record.Band, true
}

// Record returns the stored AgeRecord (band and asked-at timestamp), or false when unanswered or corrupt.
func (g *AgeGate) Record() (AgeRecord, bool) {
	if g == nil {
		return AgeRecord{}, false
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	g.syncFromStoreLocked()
	if !g.loaded || g.corrupt {
		return AgeRecord{}, false
	}
	return g.record, true
}

// Corrupt reports whether the stored age record failed strict decoding and is failing closed.
func (g *AgeGate) Corrupt() bool {
	if g == nil {
		return true
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	g.syncFromStoreLocked()
	return g.corrupt
}

// ForceChildMode reports whether this AgeGate was configured to force child-directed mode.
func (g *AgeGate) ForceChildMode() bool {
	if g == nil {
		return true
	}
	return g.forceChildMode
}

// ConsentAge returns the effective minimum digital-consent age for this AgeGate.
func (g *AgeGate) ConsentAge() int {
	if g == nil {
		return DefaultMinorAge
	}
	return g.consentAge
}

// NeedsPrompt reports whether the game should show an age-gate screen: false when ForceChildMode
// is enabled, otherwise true until a valid band is stored.
func (g *AgeGate) NeedsPrompt() bool {
	if g == nil {
		return true
	}
	if g.forceChildMode {
		return false
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	g.syncFromStoreLocked()
	return !g.loaded || g.corrupt
}

// ChildMode reports whether the game must treat the player as a child: true when g is nil,
// ForceChildMode is enabled, no valid band is stored, the stored record is corrupt, or the
// stored band is below the configured digital-consent age.
func (g *AgeGate) ChildMode() bool {
	if g == nil || g.forceChildMode {
		return true
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	g.syncFromStoreLocked()
	return g.childModeLocked()
}

func (g *AgeGate) childModeLocked() bool {
	if g.forceChildMode || g.corrupt || !g.loaded {
		return true
	}
	return g.record.Band.BelowConsentAge(g.consentAge)
}

// SetBand stores b with the time it was asked as versioned JSON text. An invalid band is refused
// with ErrInvalidAgeBand. If persisting to storage fails, AgeGate fails closed and never keeps an
// unpersisted non-child band in memory.
func (g *AgeGate) SetBand(b AgeBand) error {
	if g == nil || !b.Valid() {
		return ErrInvalidAgeBand
	}
	g.mu.Lock()
	g.syncFromStoreLocked()
	r := AgeRecord{Band: b, AskedAt: g.nowUTC()}
	rawStr, err := encodeAgeRecord(r)
	if err != nil {
		g.mu.Unlock()
		return err
	}
	prevLastRaw := g.lastRaw
	prevHasLastRaw := g.hasLastRaw
	store := g.storage
	key := g.key
	newIsChild := g.forceChildMode || b.BelowConsentAge(g.consentAge)

	// Update in-memory state immediately when there is no store or when entering/staying in
	// child mode (fail closed immediately). For non-child bands backed by storage, wait until
	// store.Set succeeds so concurrent readers never observe an unpersisted non-child band.
	if store == nil || newIsChild {
		g.record = r
		g.loaded = true
		g.corrupt = false
	}
	listeners := slices.Clone(g.listeners)
	g.mu.Unlock()

	if store != nil {
		// Call store.Set outside g.mu because core.Storage.SetItem synchronously flushes
		// reactive computations that may read back from this AgeGate.
		err = store.Set(key, rawStr)
		if err == nil {
			g.mu.Lock()
			if g.lastRaw == prevLastRaw && g.hasLastRaw == prevHasLastRaw {
				g.record = r
				g.loaded = true
				g.corrupt = false
				g.lastRaw = rawStr
				g.hasLastRaw = true
			}
			listeners = slices.Clone(g.listeners)
			g.mu.Unlock()
		} else {
			g.mu.Lock()
			listeners = slices.Clone(g.listeners)
			g.mu.Unlock()
			if newIsChild {
				for _, l := range listeners {
					l.fn(b, true)
				}
			}
			return err
		}
	}

	for _, l := range listeners {
		l.fn(b, newIsChild)
	}
	return nil
}

// SetBirthDate computes the player's AgeBand from year, month, day relative to the gate's clock
// and persists only the derived band and asked-at timestamp. The date of birth is discarded and
// never written to storage.
func (g *AgeGate) SetBirthDate(year int, month time.Month, day int) (AgeBand, error) {
	if g == nil {
		return "", ErrInvalidBirthDate
	}
	g.mu.Lock()
	now := g.nowUTC()
	g.mu.Unlock()
	band, err := AgeBandForBirthDate(year, month, day, now)
	if err != nil {
		return "", err
	}
	if err := g.SetBand(band); err != nil {
		return "", err
	}
	return band, nil
}

// ApplyPlatformSignal applies a PlatformAgeSignal (for example from Apple's Declared Age Range or
// Google Play's Age Signals) by storing its conservative AgeBand. When sig is unavailable or
// invalid, ApplyPlatformSignal leaves existing state untouched and returns ("", false, nil).
func (g *AgeGate) ApplyPlatformSignal(sig PlatformAgeSignal) (AgeBand, bool, error) {
	if g == nil {
		return "", false, ErrInvalidAgeBand
	}
	band, ok := sig.AgeBand()
	if !ok {
		return "", false, nil
	}
	if err := g.SetBand(band); err != nil {
		return "", false, err
	}
	return band, true, nil
}

// SyncPlatformSignal queries AgeGateOptions.PlatformSignal (if configured) and applies any
// returned age band. If no PlatformSignal hook is configured or the platform reports no signal,
// it returns ("", false, nil) so the game can fall back to showing a neutral AgeGateScreen.
func (g *AgeGate) SyncPlatformSignal(ctx context.Context) (AgeBand, bool, error) {
	if g == nil {
		return "", false, ErrInvalidAgeBand
	}
	if ctx == nil {
		ctx = context.Background()
	}
	g.mu.Lock()
	provider := g.platformSignal
	g.mu.Unlock()
	if provider == nil {
		return "", false, nil
	}
	sig, err := provider(ctx)
	if err != nil {
		return "", false, err
	}
	return g.ApplyPlatformSignal(sig)
}

// OnChange registers a listener invoked whenever SetBand, SetBirthDate, ApplyPlatformSignal or
// SyncPlatformSignal updates the stored age band. Call the returned function to unsubscribe.
func (g *AgeGate) OnChange(fn func(band AgeBand, childMode bool)) func() {
	if g == nil || fn == nil {
		return func() {}
	}
	g.mu.Lock()
	g.nextSubID++
	id := g.nextSubID
	g.listeners = append(g.listeners, ageChangeListener{id: id, fn: fn})
	g.mu.Unlock()
	var once sync.Once
	return func() {
		once.Do(func() {
			g.mu.Lock()
			for i, l := range g.listeners {
				if l.id == id {
					g.listeners = append(g.listeners[:i], g.listeners[i+1:]...)
					break
				}
			}
			g.mu.Unlock()
		})
	}
}

// RequireParentalGate enforces gate when ChildMode is true and calls done once with whether the
// caller may proceed. When ChildMode is false, done(true) runs immediately without showing gate.
// When ChildMode is true and gate is nil, RequireParentalGate fails closed and calls done(false).
func (g *AgeGate) RequireParentalGate(gate ParentalGateFunc, done func(passed bool)) {
	answer := func(ok bool) {
		if done != nil {
			done(ok)
		}
	}
	if g != nil && !g.ChildMode() {
		answer(true)
		return
	}
	if gate == nil {
		answer(false)
		return
	}
	var answered atomic.Bool
	gate(func(passed bool) {
		if answered.Swap(true) {
			return
		}
		answer(passed)
	})
}

// OpenURL opens external URL u through cx.OpenURL, requiring parentalGate to pass whenever
// ageGate is non-nil and in ChildMode. When ChildMode is true and parentalGate is nil, OpenURL
// fails closed without opening u and calls done(false). When ageGate is nil or not in ChildMode,
// u opens directly without invoking parentalGate. done may be nil.
func OpenURL(cx *core.Scope, u string, ageGate *AgeGate, parentalGate ParentalGateFunc, done func(opened bool)) {
	answer := func(opened bool) {
		if done != nil {
			done(opened)
		}
	}
	if cx == nil || core.CheckURL(u) != nil {
		answer(false)
		return
	}
	if ageGate == nil || !ageGate.ChildMode() {
		cx.OpenURL(u, answer)
		return
	}
	if parentalGate == nil {
		answer(false)
		return
	}
	var answered atomic.Bool
	parentalGate(func(passed bool) {
		if answered.Swap(true) {
			return
		}
		cx.Post(func() {
			if !passed {
				answer(false)
				return
			}
			cx.OpenURL(u, answer)
		})
	})
}
