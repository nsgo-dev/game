package liveops

import (
	"time"

	"github.com/nsgo-dev/game/pkg/online/liveops/consent"
	"github.com/nsgo-dev/nsgo/core"
)

const (
	DefaultAgeGateKey = consent.DefaultAgeGateKey
	AgeRecordVersion  = 1
	DefaultConsentAge = consent.DefaultConsentAge
	DefaultMinorAge   = consent.DefaultMinorAge
)

// ageGateEnvelope documents the JSON wire schema verified by TestAgeRecordExamplesOnFormatsPage.
type ageGateEnvelope struct {
	Version int       `json:"version"`
	Band    AgeBand   `json:"band"`
	AskedAt time.Time `json:"asked_at"`
}

var (
	ErrInvalidAgeBand       = consent.ErrInvalidAgeBand
	ErrInvalidBirthDate     = consent.ErrInvalidBirthDate
	ErrChildModeRestricted  = consent.ErrChildModeRestricted
	ErrParentalGateRequired = consent.ErrParentalGateRequired
	ErrParentalGateFailed   = consent.ErrParentalGateFailed
)

type AgeBand = consent.AgeBand

const (
	Under13   = consent.Under13
	Age13To15 = consent.Age13To15
	Age16To17 = consent.Age16To17
	Adult     = consent.Adult
)

func AgeBandForAge(age int) AgeBand { return consent.AgeBandForAge(age) }

func AgeBandForBirthDate(year int, month time.Month, day int, now time.Time) (AgeBand, error) {
	return consent.AgeBandForBirthDate(year, month, day, now)
}

func DefaultRegionConsentAges() map[string]int { return consent.DefaultRegionConsentAges() }

func ConsentAgeForRegion(region string, overrides map[string]int) int {
	return consent.ConsentAgeForRegion(region, overrides)
}

type PlatformAgeSignalSource = consent.PlatformAgeSignalSource

const (
	PlatformAgeSignalNone       = consent.PlatformAgeSignalNone
	PlatformAgeSignalApple      = consent.PlatformAgeSignalApple
	PlatformAgeSignalGooglePlay = consent.PlatformAgeSignalGooglePlay
	PlatformAgeSignalCustom     = consent.PlatformAgeSignalCustom
)

type PlatformAgeSignal = consent.PlatformAgeSignal
type ParentalGateFunc = consent.ParentalGateFunc
type AgeRecord = consent.AgeRecord
type AgeStorage = consent.AgeStorage

func CoreAgeStorage(store core.Storage) AgeStorage { return consent.CoreAgeStorage(store) }

type AgeGateOptions = consent.AgeGateOptions
type AgeGate = consent.AgeGate

func NewAgeGate(storage AgeStorage, key string) *AgeGate {
	return consent.NewAgeGate(storage, key)
}

func NewAgeGateWithOptions(opts AgeGateOptions) *AgeGate {
	return consent.NewAgeGateWithOptions(opts)
}

func OpenURL(cx *core.Scope, u string, ageGate *AgeGate, parentalGate ParentalGateFunc, done func(opened bool)) {
	consent.OpenURL(cx, u, ageGate, parentalGate, done)
}
