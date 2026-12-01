package analytics

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
)

// Default validation caps applied by DefaultLimits.
const (
	DefaultMaxEventNameLength      = 64
	DefaultMaxProperties           = 32
	DefaultMaxPropertyKeyLength    = 64
	DefaultMaxPropertyStringLength = 256
	DefaultMaxEventBytes           = 16 << 10
	DefaultMaxBatchBytes           = 1 << 20
	DefaultMaxBatchEvents          = 1000
	DefaultMaxContextLength        = 128
)

// Sentinel errors returned by event, property and catalog validation.
var (
	ErrInvalidEventName     = errors.New("analytics: invalid event name")
	ErrInvalidPropertyKey   = errors.New("analytics: invalid property key")
	ErrForbiddenPropertyKey = errors.New("analytics: forbidden property key")
	ErrInvalidPropertyValue = errors.New("analytics: property value must be a finite JSON scalar")
	ErrTooManyProperties    = errors.New("analytics: too many properties")
	ErrPropertyTooLarge     = errors.New("analytics: property value exceeds size cap")
	ErrEventTooLarge        = errors.New("analytics: event exceeds size cap")
	ErrInvalidContext       = errors.New("analytics: invalid event context field")
	ErrUnknownEvent         = errors.New("analytics: unknown event name")
	ErrMissingProperty      = errors.New("analytics: missing required property")
	ErrPropertyTypeMismatch = errors.New("analytics: property type mismatch")
	ErrProfileNotFound      = errors.New("analytics: account profile not found")
	ErrInvalidAccount       = errors.New("analytics: invalid account")
)

// forbiddenPropertyKeys is the canonical set of keys refused everywhere so
// personal data (emails, phone numbers, credentials, addresses and free text)
// never enters the analytics queue or collector.
var forbiddenPropertyKeys = map[string]struct{}{
	"access_token":   {},
	"address":        {},
	"bio":            {},
	"card_number":    {},
	"chat":           {},
	"comment":        {},
	"credit_card":    {},
	"e_mail":         {},
	"email":          {},
	"first_name":     {},
	"free_text":      {},
	"full_name":      {},
	"ip":             {},
	"ip_address":     {},
	"last_name":      {},
	"message":        {},
	"mobile":         {},
	"notes":          {},
	"passwd":         {},
	"password":       {},
	"phone":          {},
	"phone_number":   {},
	"real_name":      {},
	"refresh_token":  {},
	"secret":         {},
	"ssn":            {},
	"street_address": {},
	"token":          {},
	"user_input":     {},
}

var sortedForbiddenKeys = func() []string {
	keys := make([]string, 0, len(forbiddenPropertyKeys))
	for k := range forbiddenPropertyKeys {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}()

// ForbiddenKeys returns a sorted copy of the documented list of property keys
// that must never be sent in analytics events or account property updates
// (emails, phone numbers, credentials, IP addresses, legal names and free text).
func ForbiddenKeys() []string {
	return slices.Clone(sortedForbiddenKeys)
}

// IsForbiddenKey reports whether key matches one of the forbidden PII or free-text keys.
// Comparison is ASCII case-insensitive and normalizes '-' and '.' separators to '_'.
func IsForbiddenKey(key string) bool {
	if _, ok := forbiddenPropertyKeys[key]; ok {
		return true
	}
	// Fast ASCII check to avoid allocating for already-lowercase keys without '-' or '.'.
	needsNorm := false
	for i := 0; i < len(key); i++ {
		c := key[i]
		if (c >= 'A' && c <= 'Z') || c == '-' || c == '.' {
			needsNorm = true
			break
		}
	}
	if !needsNorm {
		return false
	}
	var buf [DefaultMaxPropertyKeyLength]byte
	if len(key) <= len(buf) {
		for i := 0; i < len(key); i++ {
			c := key[i]
			switch {
			case c >= 'A' && c <= 'Z':
				buf[i] = c + ('a' - 'A')
			case c == '-' || c == '.':
				buf[i] = '_'
			default:
				buf[i] = c
			}
		}
		_, ok := forbiddenPropertyKeys[string(buf[:len(key)])]
		return ok
	}
	norm := strings.Map(func(r rune) rune {
		if r >= 'A' && r <= 'Z' {
			return r + ('a' - 'A')
		}
		if r == '-' || r == '.' {
			return '_'
		}
		return r
	}, key)
	_, ok := forbiddenPropertyKeys[norm]
	return ok
}

// Limits configures validation size caps for events and properties.
// Zero fields fall back to DefaultLimits().
type Limits struct {
	MaxEventNameLength      int
	MaxProperties           int
	MaxPropertyKeyLength    int
	MaxPropertyStringLength int
	MaxEventBytes           int
}

// DefaultLimits returns the default validation caps.
func DefaultLimits() Limits {
	return Limits{
		MaxEventNameLength:      DefaultMaxEventNameLength,
		MaxProperties:           DefaultMaxProperties,
		MaxPropertyKeyLength:    DefaultMaxPropertyKeyLength,
		MaxPropertyStringLength: DefaultMaxPropertyStringLength,
		MaxEventBytes:           DefaultMaxEventBytes,
	}
}

func (l Limits) normalized() Limits {
	d := DefaultLimits()
	if l.MaxEventNameLength <= 0 {
		l.MaxEventNameLength = d.MaxEventNameLength
	}
	if l.MaxProperties <= 0 {
		l.MaxProperties = d.MaxProperties
	}
	if l.MaxPropertyKeyLength <= 0 {
		l.MaxPropertyKeyLength = d.MaxPropertyKeyLength
	}
	if l.MaxPropertyStringLength <= 0 {
		l.MaxPropertyStringLength = d.MaxPropertyStringLength
	}
	if l.MaxEventBytes <= 0 {
		l.MaxEventBytes = d.MaxEventBytes
	}
	return l
}

// ValidateEventName checks that name is a non-empty identifier within maxLen
// bytes starting with an ASCII letter and containing only ASCII letters,
// digits, '_', '.' or '-'.
func ValidateEventName(name string, maxLen int) error {
	if maxLen <= 0 {
		maxLen = DefaultMaxEventNameLength
	}
	if !validIdentifier(name, maxLen) {
		return fmt.Errorf("%w: %q", ErrInvalidEventName, name)
	}
	return nil
}

// ValidatePropertyKey checks that key is a valid identifier within maxLen bytes
// and is not in ForbiddenKeys.
func ValidatePropertyKey(key string, maxLen int) error {
	if maxLen <= 0 {
		maxLen = DefaultMaxPropertyKeyLength
	}
	if !validIdentifier(key, maxLen) {
		return fmt.Errorf("%w: %q", ErrInvalidPropertyKey, key)
	}
	if IsForbiddenKey(key) {
		return fmt.Errorf("%w: %q", ErrForbiddenPropertyKey, key)
	}
	return nil
}

func validIdentifier(s string, maxLen int) bool {
	if len(s) == 0 || len(s) > maxLen {
		return false
	}
	first := s[0]
	if !((first >= 'a' && first <= 'z') || (first >= 'A' && first <= 'Z')) {
		return false
	}
	for i := 1; i < len(s); i++ {
		c := s[i]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_' || c == '.' || c == '-' {
			continue
		}
		return false
	}
	return true
}

// ValidatePropertyValue checks that v is a finite JSON scalar (nil, bool,
// integer, finite float, finite json.Number or string within maxStringLen).
// Objects, slices, structs and non-finite floats are refused.
func ValidatePropertyValue(v any, maxStringLen int) error {
	if maxStringLen <= 0 {
		maxStringLen = DefaultMaxPropertyStringLength
	}
	switch x := v.(type) {
	case nil, bool, int, int8, int16, int32, int64, uint, uint8, uint16, uint32, uint64:
		return nil
	case float32:
		if math.IsNaN(float64(x)) || math.IsInf(float64(x), 0) {
			return ErrInvalidPropertyValue
		}
		return nil
	case float64:
		if math.IsNaN(x) || math.IsInf(x, 0) {
			return ErrInvalidPropertyValue
		}
		return nil
	case json.Number:
		f, err := x.Float64()
		if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
			return ErrInvalidPropertyValue
		}
		return nil
	case string:
		if len(x) > maxStringLen {
			return fmt.Errorf("%w: string length %d exceeds %d", ErrPropertyTooLarge, len(x), maxStringLen)
		}
		return nil
	default:
		return fmt.Errorf("%w: unsupported type %T", ErrInvalidPropertyValue, v)
	}
}

// ValidateProperties validates a property map against limits without allocating
// on the valid fast path.
func ValidateProperties(props map[string]any, limits Limits) error {
	lim := limits.normalized()
	if len(props) > lim.MaxProperties {
		return fmt.Errorf("%w: got %d, max %d", ErrTooManyProperties, len(props), lim.MaxProperties)
	}
	for k, v := range props {
		if err := ValidatePropertyKey(k, lim.MaxPropertyKeyLength); err != nil {
			return err
		}
		if err := ValidatePropertyValue(v, lim.MaxPropertyStringLength); err != nil {
			return fmt.Errorf("property %q: %w", k, err)
		}
	}
	return nil
}

// ValidateEvent checks an event's name, context field lengths, properties and
// approximate encoded byte budget without allocating on the valid fast path.
func ValidateEvent(ev Event, limits Limits) error {
	lim := limits.normalized()
	if err := ValidateEventName(ev.Name, lim.MaxEventNameLength); err != nil {
		return err
	}
	if err := validateContextField("install", ev.Install); err != nil {
		return err
	}
	if err := validateContextField("session", ev.Session); err != nil {
		return err
	}
	if err := validateContextField("app_version", ev.AppVersion); err != nil {
		return err
	}
	if err := validateContextField("platform", ev.Platform); err != nil {
		return err
	}
	if err := validateContextField("locale", ev.Locale); err != nil {
		return err
	}
	if ev.Seq > math.MaxInt64 {
		return fmt.Errorf("%w: seq exceeds max int64", ErrInvalidContext)
	}
	if err := ValidateProperties(ev.Properties, lim); err != nil {
		return err
	}
	if approxEventBytes(ev) > lim.MaxEventBytes {
		return fmt.Errorf("%w: exceeds %d bytes", ErrEventTooLarge, lim.MaxEventBytes)
	}
	return nil
}

func validateContextField(field, val string) error {
	if len(val) > DefaultMaxContextLength {
		return fmt.Errorf("%w: %s exceeds %d bytes", ErrInvalidContext, field, DefaultMaxContextLength)
	}
	for i := 0; i < len(val); i++ {
		if val[i] < 0x20 || val[i] == 0x7f {
			return fmt.Errorf("%w: %s contains control byte", ErrInvalidContext, field)
		}
	}
	return nil
}

// approxEventBytes computes a conservative upper-bound estimate of the JSON
// line length for ev with zero allocations.
func approxEventBytes(ev Event) int {
	// Base JSON framing + timestamps + seq.
	n := 128 + len(ev.Name) + len(ev.Install) + len(ev.Session) + len(ev.AppVersion) + len(ev.Platform) + len(ev.Locale)
	for k, v := range ev.Properties {
		n += len(k) + 8
		switch x := v.(type) {
		case string:
			n += len(x) + 4
		case json.Number:
			n += len(x) + 2
		default:
			n += 24
		}
	}
	return n
}
