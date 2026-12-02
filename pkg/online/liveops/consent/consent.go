// Package consent is experimental: its API and documented formats may change in a minor release; see https://nsgo.games/docs/stability/.
//
// Package consent manages per-purpose player privacy consent records backed by
// key-value storage without importing net/http or online service clients, so UI
// packages such as pkg/gameui can present consent prompts and settings screens
// without forcing network dependencies onto offline games.
package consent

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/nsgo-dev/nsgo/core"
)

// DefaultConsentManagerKey is the storage key used by Consent when no key is provided.
const DefaultConsentManagerKey = "liveops.consent"

// DefaultLegacyAnalyticsKey is the pre-migration Analytics consent key checked
// when Key has no record yet.
const DefaultLegacyAnalyticsKey = "liveops.analytics.consent"

// ConsentRecordVersion is the schema version stored in the JSON consent envelope.
const ConsentRecordVersion = 1

// ErrInvalidConsentRecord is returned when a consent mutation specifies an undeclared purpose,
// an invalid ConsentChoice, or an empty source.
var ErrInvalidConsentRecord = errors.New("liveops: invalid consent record")

// Purpose is what a player's data is collected for, each consented to separately.
type Purpose string

const (
	// AnalyticsPurpose covers gameplay telemetry and product analytics.
	AnalyticsPurpose Purpose = "analytics"
	// CrashPurpose covers crash diagnostics, stack traces and optional state snapshots.
	CrashPurpose Purpose = "crash"
	// PersonalizationPurpose covers tailored in-game offers, recommendations and content.
	PersonalizationPurpose Purpose = "personalization"
	// MarketingPurpose covers campaign attribution, promotional messaging and third-party sharing.
	MarketingPurpose Purpose = "marketing"
)

// Standard consent record sources recorded in ConsentRecord.Source.
const (
	// ConsentSourcePrompt records a choice made on the first-launch or policy-update prompt.
	ConsentSourcePrompt = "prompt"
	// ConsentSourceSettings records a choice changed from the in-game privacy settings screen.
	ConsentSourceSettings = "settings"
	// ConsentSourceDefault records a choice applied by a default or regional preset.
	ConsentSourceDefault = "default"
	// ConsentSourceGPC records an opt-out honoured from a browser Global Privacy Control signal.
	ConsentSourceGPC = "gpc"
	// ConsentSourceMigration records a choice migrated from a legacy Analytics consent key.
	ConsentSourceMigration = "migration"
)

// Regime is the default a Consent applies before the player chooses: OptIn allows nothing until
// the player grants it, OptOut allows everything until the player denies it.
type Regime int

const (
	// OptIn denies data collection until the player explicitly grants consent (GDPR / ePrivacy default).
	OptIn Regime = iota
	// OptOut allows data collection until the player opts out or a Global Privacy Control signal applies (CCPA / CPRA).
	OptOut
)

// String returns "opt_in" or "opt_out".
func (r Regime) String() string {
	switch r {
	case OptOut:
		return "opt_out"
	default:
		return "opt_in"
	}
}

// ConsentChoice is a player's answer for one purpose.
type ConsentChoice int

const (
	// UnknownChoice means the player has not answered for this purpose under the current policy.
	UnknownChoice ConsentChoice = iota
	// GrantedChoice means the player explicitly allowed this purpose.
	GrantedChoice
	// DeniedChoice means the player declined, revoked, or opted out of this purpose.
	DeniedChoice
)

// String returns "unknown", "granted" or "denied".
func (v ConsentChoice) String() string {
	switch v {
	case GrantedChoice:
		return "granted"
	case DeniedChoice:
		return "denied"
	default:
		return "unknown"
	}
}

// MarshalJSON encodes ConsentChoice as a readable JSON string ("unknown", "granted" or "denied").
func (v ConsentChoice) MarshalJSON() ([]byte, error) {
	if !validChoice(v) {
		return nil, fmt.Errorf("liveops: invalid consent choice %d", v)
	}
	return json.Marshal(v.String())
}

// UnmarshalJSON decodes ConsentChoice from either its canonical string form ("unknown", "granted",
// "denied") or legacy integer form (0, 1, 2). Any other value fails decoding so callers fail closed.
func (v *ConsentChoice) UnmarshalJSON(data []byte) error {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return errors.New("liveops: empty or null consent choice")
	}
	if trimmed[0] == '"' {
		var s string
		if err := json.Unmarshal(trimmed, &s); err != nil {
			return err
		}
		switch s {
		case "unknown":
			*v = UnknownChoice
			return nil
		case "granted":
			*v = GrantedChoice
			return nil
		case "denied":
			*v = DeniedChoice
			return nil
		default:
			return fmt.Errorf("liveops: unrecognized consent choice %q", s)
		}
	}
	var n int
	if err := json.Unmarshal(trimmed, &n); err != nil {
		return err
	}
	c := ConsentChoice(n)
	if !validChoice(c) {
		return fmt.Errorf("liveops: unrecognized consent choice %d", n)
	}
	*v = c
	return nil
}

// ConsentRecord is one stored answer: the choice, when it was made, the version of the privacy
// policy it was made under and where it was made, such as "prompt", "settings", "default" or "gpc".
type ConsentRecord struct {
	Choice ConsentChoice `json:"choice"`
	At     time.Time     `json:"at"`
	Policy string        `json:"policy"`
	Source string        `json:"source"`
}

// PurposeSpec declares one consent purpose that the game presents to players and gates features on.
type PurposeSpec struct {
	// Purpose is the stable identifier persisted in the consent record.
	Purpose Purpose
	// TitleKey is the optional l10n key for the purpose heading.
	// Defaults to "privacy.purpose.<id>.title" when empty.
	TitleKey string
	// DescriptionKey is the optional l10n key for the purpose explanation.
	// Defaults to "privacy.purpose.<id>.description" when empty.
	DescriptionKey string
	// Title is the fallback English heading when no localization catalog overrides TitleKey.
	Title string
	// Description is the fallback English explanation when no localization catalog overrides DescriptionKey.
	Description string
	// RespectsGPC reports whether a Global Privacy Control signal opts this purpose out.
	RespectsGPC bool
}

// DefaultPurposes returns the four built-in consent purposes (analytics, crash, personalization
// and marketing) with default English copy, l10n keys and Global Privacy Control rules.
func DefaultPurposes() []PurposeSpec {
	return []PurposeSpec{
		{
			Purpose:        AnalyticsPurpose,
			TitleKey:       "privacy.purpose.analytics.title",
			DescriptionKey: "privacy.purpose.analytics.description",
			Title:          "Analytics",
			Description:    "Gameplay events to help improve balance and performance.",
			RespectsGPC:    true,
		},
		{
			Purpose:        CrashPurpose,
			TitleKey:       "privacy.purpose.crash.title",
			DescriptionKey: "privacy.purpose.crash.description",
			Title:          "Crash diagnostics",
			Description:    "Error reports and game state snapshots when the game crashes.",
			RespectsGPC:    false,
		},
		{
			Purpose:        PersonalizationPurpose,
			TitleKey:       "privacy.purpose.personalization.title",
			DescriptionKey: "privacy.purpose.personalization.description",
			Title:          "Personalization",
			Description:    "Tailored in-game recommendations and offers.",
			RespectsGPC:    true,
		},
		{
			Purpose:        MarketingPurpose,
			TitleKey:       "privacy.purpose.marketing.title",
			DescriptionKey: "privacy.purpose.marketing.description",
			Title:          "Marketing",
			Description:    "Campaign measurement and promotional updates.",
			RespectsGPC:    true,
		},
	}
}

// ConsentStorage is the key-value storage a Consent keeps its records in, such as core.Storage
// adapted via CoreConsentStorage.
type ConsentStorage interface {
	Get(string) (string, bool)
	Set(string, string) error
}

type coreConsentStorage struct {
	store core.Storage
}

func (s coreConsentStorage) Get(k string) (string, bool) { return s.store.GetItem(k) }
func (s coreConsentStorage) Set(k, v string) error       { return s.store.SetItem(k, v) }

// CoreConsentStorage adapts a core.Storage to ConsentStorage. It returns nil for a zero core.Storage.
func CoreConsentStorage(store core.Storage) ConsentStorage {
	if store == (core.Storage{}) {
		return nil
	}
	return coreConsentStorage{store: store}
}

// ConsentOptions configures a Consent manager.
type ConsentOptions struct {
	// Storage persists the versioned JSON consent record in NSGo's core.Storage.
	// Ignored when Store is non-nil.
	Storage core.Storage
	// Store is an optional custom key-value text storage adapter. Takes precedence over Storage.
	Store ConsentStorage
	// Key is the storage key under which the consent record is saved (DefaultConsentManagerKey when empty).
	Key string
	// LegacyAnalyticsKey is the pre-migration Analytics consent key checked when Key has no record yet
	// (DefaultConsentKey when empty).
	LegacyAnalyticsKey string
	// DisableLegacyMigration disables migrating an existing bare "granted"/"denied" value from LegacyAnalyticsKey.
	DisableLegacyMigration bool
	// Policy is the current privacy policy version string (for example "2026-11" or "v2").
	Policy string
	// Regime selects OptIn (default, fail closed) or OptOut (allowed until denied or GPC applies).
	Regime Regime
	// Purposes declares the purposes managed by this Consent instance. DefaultPurposes() is used when empty.
	Purposes []PurposeSpec
	// GPC marks a browser Global Privacy Control signal as active, opting out every purpose with RespectsGPC.
	GPC bool
	// AgeGate, when set and in ChildMode, refuses AnalyticsPurpose, PersonalizationPurpose and
	// MarketingPurpose across all regimes (including OptOut and previously granted records).
	AgeGate *AgeGate
	// Now provides the clock for ConsentRecord.At; time.Now is used when nil.
	Now func() time.Time
}

type consentEnvelope struct {
	Version int                       `json:"version"`
	Records map[Purpose]ConsentRecord `json:"records"`
}

type consentListener struct {
	id uint64
	fn func(Purpose, ConsentChoice)
}

// Consent keeps a player's consent per purpose under one privacy-policy version, in a versioned
// JSON record in its storage. An answer given under another policy version counts as no answer,
// so a policy change asks again. Any corrupt or unrecognised stored payload fails closed.
type Consent struct {
	mu           sync.Mutex
	store        ConsentStorage
	key          string
	legacyKey    string
	migrate      bool
	regime       Regime
	policy       string
	purposes     []PurposeSpec
	purposeIndex map[Purpose]PurposeSpec
	records      map[Purpose]ConsentRecord
	corrupt      bool
	gpc          bool
	ageGate      *AgeGate
	unsubAge     func()
	now          func() time.Time
	lastRaw      string
	hasLastRaw   bool
	nextSubID    uint64
	listeners    []consentListener
}

// NewConsent returns the consent stored in store under key (DefaultConsentManagerKey when empty)
// for the privacy policy version policy, defaulting to regime where the player has not answered.
func NewConsent(store ConsentStorage, key, policy string, regime Regime) *Consent {
	return NewConsentWithOptions(ConsentOptions{
		Store:  store,
		Key:    key,
		Policy: policy,
		Regime: regime,
	})
}

// NewConsentWithOptions creates a Consent manager from opts, loading any existing versioned JSON
// record, migrating a legacy bare Analytics consent value when present, and honouring Global
// Privacy Control when opts.GPC is true.
func NewConsentWithOptions(opts ConsentOptions) *Consent {
	store := opts.Store
	if store == nil {
		store = CoreConsentStorage(opts.Storage)
	}
	key := opts.Key
	if key == "" {
		key = DefaultConsentManagerKey
	}
	legacyKey := opts.LegacyAnalyticsKey
	if legacyKey == "" {
		legacyKey = DefaultLegacyAnalyticsKey
	}
	rawPurposes := opts.Purposes
	if len(rawPurposes) == 0 {
		rawPurposes = DefaultPurposes()
	}
	purposes := make([]PurposeSpec, 0, len(rawPurposes))
	index := make(map[Purpose]PurposeSpec, len(rawPurposes))
	for _, spec := range rawPurposes {
		if spec.Purpose == "" {
			continue
		}
		if _, dup := index[spec.Purpose]; dup {
			continue
		}
		if spec.TitleKey == "" {
			spec.TitleKey = "privacy.purpose." + string(spec.Purpose) + ".title"
		}
		if spec.DescriptionKey == "" {
			spec.DescriptionKey = "privacy.purpose." + string(spec.Purpose) + ".description"
		}
		if spec.Title == "" {
			spec.Title = string(spec.Purpose)
		}
		purposes = append(purposes, spec)
		index[spec.Purpose] = spec
	}
	if len(purposes) == 0 {
		for _, spec := range DefaultPurposes() {
			purposes = append(purposes, spec)
			index[spec.Purpose] = spec
		}
	}
	c := &Consent{
		store:        store,
		key:          key,
		legacyKey:    legacyKey,
		migrate:      !opts.DisableLegacyMigration,
		regime:       opts.Regime,
		policy:       opts.Policy,
		purposes:     purposes,
		purposeIndex: index,
		records:      map[Purpose]ConsentRecord{},
		gpc:          opts.GPC,
		ageGate:      opts.AgeGate,
		now:          opts.Now,
	}
	c.loadInitialLocked()
	if opts.GPC && !c.corrupt {
		_, _ = c.applyGPCLocked()
	}
	if opts.AgeGate != nil {
		c.unsubAge = opts.AgeGate.OnChange(func(_ AgeBand, childMode bool) {
			if !childMode {
				return
			}
			c.mu.Lock()
			var restricted []Purpose
			for _, spec := range c.purposes {
				if isChildRestrictedPurpose(spec.Purpose) {
					restricted = append(restricted, spec.Purpose)
				}
			}
			listeners := slices.Clone(c.listeners)
			c.mu.Unlock()
			for _, p := range restricted {
				for _, l := range listeners {
					l.fn(p, DeniedChoice)
				}
			}
		})
	}
	return c
}

// Close unsubscribes any listener registered on ConsentOptions.AgeGate.
func (c *Consent) Close() {
	if c == nil {
		return
	}
	c.mu.Lock()
	unsub := c.unsubAge
	c.unsubAge = nil
	c.mu.Unlock()
	if unsub != nil {
		unsub()
	}
}

func isChildRestrictedPurpose(p Purpose) bool {
	switch p {
	case AnalyticsPurpose, PersonalizationPurpose, MarketingPurpose:
		return true
	default:
		return false
	}
}

// ChildMode reports whether this Consent manager is linked to an AgeGate currently in child mode.
func (c *Consent) ChildMode() bool {
	return c != nil && c.ageGate != nil && c.ageGate.ChildMode()
}

// ChildRestricted reports whether purpose p is refused because child mode is currently active
// (AnalyticsPurpose, PersonalizationPurpose and MarketingPurpose).
func (c *Consent) ChildRestricted(p Purpose) bool {
	return c.ChildMode() && isChildRestrictedPurpose(p)
}

func (c *Consent) nowUTC() time.Time {
	if c.now != nil {
		return c.now().UTC()
	}
	return time.Now().UTC()
}

// SetClock sets the clock function used for ConsentRecord.At; time.Now is used when nil.
func (c *Consent) SetClock(now func() time.Time) {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.now = now
	c.mu.Unlock()
}

// Purposes returns a copy of the declared purpose specifications in declaration order.
func (c *Consent) Purposes() []PurposeSpec {
	if c == nil {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return slices.Clone(c.purposes)
}

// Policy returns the active privacy policy version string.
func (c *Consent) Policy() string {
	if c == nil {
		return ""
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.policy
}

// Regime returns the consent manager's default regime (OptIn or OptOut).
func (c *Consent) Regime() Regime {
	if c == nil {
		return OptIn
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.regime
}

// GPCActive reports whether Global Privacy Control was flagged on this Consent manager.
func (c *Consent) GPCActive() bool {
	if c == nil {
		return false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.gpc
}

// Corrupt reports whether the stored consent record failed validation and is currently failing closed.
func (c *Consent) Corrupt() bool {
	if c == nil {
		return true
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.syncFromStoreLocked()
	return c.corrupt
}

func (c *Consent) loadInitialLocked() {
	if c.store == nil {
		return
	}
	raw, ok := c.store.Get(c.key)
	if ok {
		c.lastRaw = raw
		c.hasLastRaw = true
		if c.tryMigrateBareLocked(raw) {
			return
		}
		c.parseEnvelopeLocked(raw)
		return
	}
	c.lastRaw = ""
	c.hasLastRaw = false
	if _, hasAnalytics := c.purposeIndex[AnalyticsPurpose]; hasAnalytics && c.migrate && c.legacyKey != "" && c.legacyKey != c.key {
		if legacyRaw, legacyOK := c.store.Get(c.legacyKey); legacyOK {
			if c.tryMigrateBareLocked(legacyRaw) {
				return
			}
			// Unrecognized legacy consent data fails closed rather than silently falling back to OptOut.
			c.records = map[Purpose]ConsentRecord{}
			c.corrupt = true
		}
	}
}

func (c *Consent) tryMigrateBareLocked(raw string) bool {
	if !c.migrate {
		return false
	}
	if _, hasAnalytics := c.purposeIndex[AnalyticsPurpose]; !hasAnalytics {
		return false
	}
	var choice ConsentChoice
	switch raw {
	case "granted":
		choice = GrantedChoice
	case "denied":
		choice = DeniedChoice
	default:
		return false
	}
	c.records = map[Purpose]ConsentRecord{
		AnalyticsPurpose: {
			Choice: choice,
			At:     c.nowUTC(),
			Policy: c.policy,
			Source: ConsentSourceMigration,
		},
	}
	c.corrupt = false
	_ = c.saveLocked()
	return true
}

func (c *Consent) syncFromStoreLocked() {
	if c.store == nil {
		return
	}
	raw, ok := c.store.Get(c.key)
	if ok == c.hasLastRaw && (!ok || raw == c.lastRaw) {
		return
	}
	c.lastRaw = raw
	c.hasLastRaw = ok
	if !ok {
		c.records = map[Purpose]ConsentRecord{}
		c.corrupt = false
		return
	}
	c.parseEnvelopeLocked(raw)
}

func (c *Consent) parseEnvelopeLocked(raw string) {
	c.records = map[Purpose]ConsentRecord{}
	c.corrupt = false
	dec := json.NewDecoder(strings.NewReader(raw))
	dec.DisallowUnknownFields()
	var env consentEnvelope
	if err := dec.Decode(&env); err != nil {
		c.corrupt = true
		return
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		c.corrupt = true
		return
	}
	if env.Version != ConsentRecordVersion || env.Records == nil {
		c.corrupt = true
		return
	}
	for p, r := range env.Records {
		if p == "" || !validChoice(r.Choice) {
			c.records = map[Purpose]ConsentRecord{}
			c.corrupt = true
			return
		}
		if r.Choice != UnknownChoice && r.Source == "" {
			c.records = map[Purpose]ConsentRecord{}
			c.corrupt = true
			return
		}
		if _, declared := c.purposeIndex[p]; declared {
			c.records[p] = r
		}
	}
}

func (c *Consent) validPurposeLocked(p Purpose) bool {
	_, ok := c.purposeIndex[p]
	return ok
}

func validChoice(v ConsentChoice) bool { return v >= UnknownChoice && v <= DeniedChoice }

// Allowed reports whether data may be collected for p: the player's answer under the current
// policy, or the regime's default without one. Any undeclared purpose, corrupt stored payload, or
// child-restricted purpose while AgeGate is in child mode fails closed and returns false.
func (c *Consent) Allowed(p Purpose) bool {
	if c == nil {
		return false
	}
	if c.ChildRestricted(p) {
		return false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.syncFromStoreLocked()
	return c.allowedLocked(p)
}

func (c *Consent) allowedLocked(p Purpose) bool {
	spec, declared := c.purposeIndex[p]
	if !declared || c.corrupt {
		return false
	}
	r, ok := c.records[p]
	if !ok || r.Policy != c.policy || r.Choice == UnknownChoice {
		if c.gpc && spec.RespectsGPC {
			return false
		}
		return c.regime == OptOut
	}
	return r.Choice == GrantedChoice
}

// Choice returns the player's recorded ConsentChoice for p under the current policy version,
// DeniedChoice when p is refused by child mode, or UnknownChoice when unanswered, under an older
// policy version, undeclared, or corrupt.
func (c *Consent) Choice(p Purpose) ConsentChoice {
	if c == nil {
		return UnknownChoice
	}
	childRestricted := c.ChildRestricted(p)
	c.mu.Lock()
	defer c.mu.Unlock()
	c.syncFromStoreLocked()
	if !c.validPurposeLocked(p) || c.corrupt {
		return UnknownChoice
	}
	if childRestricted {
		return DeniedChoice
	}
	r, ok := c.records[p]
	if !ok || r.Policy != c.policy {
		return UnknownChoice
	}
	return r.Choice
}

// Record returns the stored ConsentRecord for p (even if made under a previous policy version so
// settings screens can display when consent was last updated). Returns false when absent,
// undeclared, or corrupt.
func (c *Consent) Record(p Purpose) (ConsentRecord, bool) {
	if c == nil {
		return ConsentRecord{}, false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.syncFromStoreLocked()
	if !c.validPurposeLocked(p) || c.corrupt {
		return ConsentRecord{}, false
	}
	r, ok := c.records[p]
	return r, ok
}

// Snapshot returns a copy of all valid stored consent records keyed by purpose.
func (c *Consent) Snapshot() map[Purpose]ConsentRecord {
	if c == nil {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.syncFromStoreLocked()
	if c.corrupt {
		return map[Purpose]ConsentRecord{}
	}
	out := make(map[Purpose]ConsentRecord, len(c.records))
	for p, r := range c.records {
		out[p] = r
	}
	return out
}

// RequiresPrompt reports whether the player must be asked about p: there is no answer, the stored
// record is corrupt, or the recorded answer was made under another policy version. Purposes
// refused unconditionally by child mode do not require a prompt unless the stored record is corrupt.
func (c *Consent) RequiresPrompt(p Purpose) bool {
	if c == nil {
		return true
	}
	childMode := c.ChildMode()
	c.mu.Lock()
	defer c.mu.Unlock()
	c.syncFromStoreLocked()
	return c.requiresPromptLocked(p, c.policy, childMode)
}

// RequiresPromptForPolicy reports whether any declared purpose lacks an explicit answer under
// policyVersion (or the stored record is corrupt), indicating the consent prompt should be shown.
func (c *Consent) RequiresPromptForPolicy(policyVersion string) bool {
	if c == nil {
		return true
	}
	childMode := c.ChildMode()
	c.mu.Lock()
	defer c.mu.Unlock()
	c.syncFromStoreLocked()
	if c.corrupt {
		return true
	}
	for _, spec := range c.purposes {
		if c.requiresPromptLocked(spec.Purpose, policyVersion, childMode) {
			return true
		}
	}
	return false
}

// NeedsPrompt reports whether any declared purpose requires a prompt under the active policy version.
func (c *Consent) NeedsPrompt() bool {
	if c == nil {
		return true
	}
	childMode := c.ChildMode()
	c.mu.Lock()
	defer c.mu.Unlock()
	c.syncFromStoreLocked()
	if c.corrupt {
		return true
	}
	for _, spec := range c.purposes {
		if c.requiresPromptLocked(spec.Purpose, c.policy, childMode) {
			return true
		}
	}
	return false
}

func (c *Consent) requiresPromptLocked(p Purpose, policyVersion string, childMode bool) bool {
	if !c.validPurposeLocked(p) || c.corrupt {
		return true
	}
	if childMode && isChildRestrictedPurpose(p) {
		return false
	}
	r, ok := c.records[p]
	return !ok || r.Policy != policyVersion || r.Choice == UnknownChoice
}

// Set records choice v for p under the current policy, made at source, and saves it. An undeclared
// purpose, invalid choice, or empty source is refused with ErrInvalidConsentRecord.
func (c *Consent) Set(p Purpose, v ConsentChoice, source string) error {
	if c == nil {
		return ErrInvalidConsentRecord
	}
	return c.SetAll(map[Purpose]ConsentChoice{p: v}, source)
}

// SetAll atomically validates and records choices for one or more purposes under the current policy
// with a single storage write. If any entry is invalid, nothing is modified. Granting a purpose
// refused by child mode (analytics, personalization, marketing) returns ErrChildModeRestricted.
func (c *Consent) SetAll(choices map[Purpose]ConsentChoice, source string) error {
	if c == nil || len(choices) == 0 || source == "" {
		return ErrInvalidConsentRecord
	}
	childMode := c.ChildMode()
	c.mu.Lock()
	c.syncFromStoreLocked()
	for p, v := range choices {
		if !c.validPurposeLocked(p) || !validChoice(v) {
			c.mu.Unlock()
			return ErrInvalidConsentRecord
		}
		if childMode && isChildRestrictedPurpose(p) && v == GrantedChoice {
			c.mu.Unlock()
			return ErrChildModeRestricted
		}
	}

	now := c.nowUTC()
	prevRecords := make(map[Purpose]ConsentRecord, len(c.records))
	for p, r := range c.records {
		prevRecords[p] = r
	}
	prevCorrupt := c.corrupt
	prevLastRaw := c.lastRaw
	prevHasLastRaw := c.hasLastRaw
	if c.corrupt {
		c.records = map[Purpose]ConsentRecord{}
		c.corrupt = false
	}

	changed := make([]struct {
		p Purpose
		v ConsentChoice
	}, 0, len(choices))
	for _, spec := range c.purposes {
		v, ok := choices[spec.Purpose]
		if !ok {
			continue
		}
		c.records[spec.Purpose] = ConsentRecord{Choice: v, At: now, Policy: c.policy, Source: source}
		changed = append(changed, struct {
			p Purpose
			v ConsentChoice
		}{p: spec.Purpose, v: v})
	}

	var rawStr string
	var err error
	store := c.store
	key := c.key
	if store != nil {
		var raw []byte
		raw, err = json.Marshal(consentEnvelope{
			Version: ConsentRecordVersion,
			Records: c.records,
		})
		if err == nil {
			rawStr = string(raw)
		}
	}
	listeners := slices.Clone(c.listeners)
	c.mu.Unlock()

	if err == nil && store != nil {
		// Call store.Set outside c.mu because core.Storage.SetItem synchronously flushes
		// reactive computations that may read back from this Consent instance.
		err = store.Set(key, rawStr)
		if err == nil {
			c.mu.Lock()
			if c.lastRaw == prevLastRaw && c.hasLastRaw == prevHasLastRaw {
				c.lastRaw = rawStr
				c.hasLastRaw = true
			}
			listeners = slices.Clone(c.listeners)
			c.mu.Unlock()
		}
	}

	if err != nil {
		c.mu.Lock()
		// Fail closed on save failure: never keep an unpersisted Grant in memory,
		// while preserving revocations/denials so data collection stops immediately.
		for p, v := range choices {
			if v == GrantedChoice {
				if prev, existed := prevRecords[p]; existed && !prevCorrupt {
					c.records[p] = prev
				} else {
					delete(c.records, p)
				}
			}
		}
		if prevCorrupt {
			c.corrupt = true
		}
		listeners = slices.Clone(c.listeners)
		c.mu.Unlock()
	}

	if err == nil {
		for _, item := range changed {
			for _, l := range listeners {
				l.fn(item.p, item.v)
			}
		}
	} else {
		// Still notify listeners for denials/revocations so buffering providers purge immediately.
		for _, item := range changed {
			if item.v != GrantedChoice {
				for _, l := range listeners {
					l.fn(item.p, item.v)
				}
			}
		}
	}
	return err
}

// GrantAll grants every declared purpose under the current policy from source.
func (c *Consent) GrantAll(source string) error {
	if c == nil {
		return ErrInvalidConsentRecord
	}
	c.mu.Lock()
	choices := make(map[Purpose]ConsentChoice, len(c.purposes))
	for _, spec := range c.purposes {
		choices[spec.Purpose] = GrantedChoice
	}
	c.mu.Unlock()
	return c.SetAll(choices, source)
}

// DenyAll denies every declared purpose under the current policy from source.
func (c *Consent) DenyAll(source string) error {
	if c == nil {
		return ErrInvalidConsentRecord
	}
	c.mu.Lock()
	choices := make(map[Purpose]ConsentChoice, len(c.purposes))
	for _, spec := range c.purposes {
		choices[spec.Purpose] = DeniedChoice
	}
	c.mu.Unlock()
	return c.SetAll(choices, source)
}

// ApplyGPC honours a browser Global Privacy Control signal by recording DeniedChoice with
// ConsentSourceGPC for every declared purpose whose PurposeSpec.RespectsGPC is true.
func (c *Consent) ApplyGPC() error {
	if c == nil {
		return ErrInvalidConsentRecord
	}
	c.mu.Lock()
	c.syncFromStoreLocked()
	c.gpc = true
	if c.corrupt {
		c.mu.Unlock()
		return nil
	}
	prevLastRaw := c.lastRaw
	prevHasLastRaw := c.hasLastRaw
	changed, rawStr, hasSave, err := c.prepareGPCLocked()
	store := c.store
	key := c.key
	listeners := slices.Clone(c.listeners)
	c.mu.Unlock()

	if err == nil && hasSave && store != nil {
		err = store.Set(key, rawStr)
		if err == nil {
			c.mu.Lock()
			if c.lastRaw == prevLastRaw && c.hasLastRaw == prevHasLastRaw {
				c.lastRaw = rawStr
				c.hasLastRaw = true
			}
			listeners = slices.Clone(c.listeners)
			c.mu.Unlock()
		}
	}

	for _, p := range changed {
		for _, l := range listeners {
			l.fn(p, DeniedChoice)
		}
	}
	return err
}

func (c *Consent) prepareGPCLocked() ([]Purpose, string, bool, error) {
	now := c.nowUTC()
	var changed []Purpose
	for _, spec := range c.purposes {
		if !spec.RespectsGPC {
			continue
		}
		cur, ok := c.records[spec.Purpose]
		if ok && cur.Policy == c.policy && cur.Choice == DeniedChoice {
			continue
		}
		c.records[spec.Purpose] = ConsentRecord{
			Choice: DeniedChoice,
			At:     now,
			Policy: c.policy,
			Source: ConsentSourceGPC,
		}
		changed = append(changed, spec.Purpose)
	}
	if len(changed) == 0 || c.store == nil {
		return changed, "", false, nil
	}
	raw, err := json.Marshal(consentEnvelope{
		Version: ConsentRecordVersion,
		Records: c.records,
	})
	if err != nil {
		return changed, "", false, err
	}
	return changed, string(raw), true, nil
}

func (c *Consent) applyGPCLocked() ([]Purpose, error) {
	changed, rawStr, hasSave, err := c.prepareGPCLocked()
	if err != nil || !hasSave || c.store == nil {
		return changed, err
	}
	if err := c.store.Set(c.key, rawStr); err != nil {
		return changed, err
	}
	c.lastRaw = rawStr
	c.hasLastRaw = true
	return changed, nil
}

// OnChange registers a listener invoked whenever a purpose's consent choice is updated via
// Set, SetAll, GrantAll, DenyAll, or ApplyGPC. Call the returned function to unsubscribe.
func (c *Consent) OnChange(fn func(Purpose, ConsentChoice)) func() {
	if c == nil || fn == nil {
		return func() {}
	}
	c.mu.Lock()
	c.nextSubID++
	id := c.nextSubID
	c.listeners = append(c.listeners, consentListener{id: id, fn: fn})
	c.mu.Unlock()
	return func() {
		c.mu.Lock()
		for i, l := range c.listeners {
			if l.id == id {
				c.listeners = append(c.listeners[:i], c.listeners[i+1:]...)
				break
			}
		}
		c.mu.Unlock()
	}
}

func (c *Consent) saveLocked() error {
	if c.store == nil {
		return nil
	}
	raw, err := json.Marshal(consentEnvelope{
		Version: ConsentRecordVersion,
		Records: c.records,
	})
	if err != nil {
		return err
	}
	s := string(raw)
	if err := c.store.Set(c.key, s); err != nil {
		return err
	}
	c.lastRaw = s
	c.hasLastRaw = true
	return nil
}
