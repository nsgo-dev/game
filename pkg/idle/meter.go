package idle

import (
	"encoding/json"
	"fmt"
	"math"
	"time"

	"go.yaml.in/yaml/v3"
)

// MeterStateVersion is the MeterState schema version written by Meter.State
// and accepted by Meter.Restore and strict JSON/YAML decoding.
const MeterStateVersion = 1

// Meter refills whole units at Interval while Value is below Max. Value may
// exceed Max after Add, which pauses refilling until spending brings it down.
//
// Like Offline, Meter drops monotonic clock readings, credits nothing and
// never takes units away when the clock moves backwards, and keeps a Seen
// high-water mark so setting the device clock back and forward again cannot
// grant extra refills. Pass now explicitly for deterministic tests, or set
// Clock to an optional trusted wall-clock source such as a backend server time.
// Persist the meter through Meter.State and Meter.Restore.
type Meter struct {
	// Max is the normal capacity at which refilling stops.
	Max int
	// Interval is the elapsed time required for one refill unit.
	Interval time.Duration
	// ValueNow is the persisted current value, including any over-cap grant.
	ValueNow int
	// Anchor is the last persisted point from which refill time is measured.
	Anchor time.Time
	// Seen is the latest wall-clock time observed by the meter. It stays at or
	// above Anchor and acts as a high-water mark against clock rewinds.
	Seen time.Time
	// Clock is an optional trusted wall-clock source (such as a server time
	// from the game's backend). Methods use now when it is non-zero and call
	// Clock when now is zero.
	Clock TimeSource
}

// MeterState is the persisted state of a Meter in a versioned form that
// encodes deterministically to JSON or YAML. Decoding from either format
// refuses unknown fields, null values, trailing data and invalid states.
type MeterState struct {
	// Version is MeterStateVersion.
	Version int `json:"version" yaml:"version"`
	// Value is the stored meter count at Anchor, including any over-cap grant.
	Value int `json:"value" yaml:"value"`
	// Anchor is the UTC wall-clock timestamp from which the next refill is measured.
	Anchor time.Time `json:"anchor,omitzero" yaml:"anchor,omitempty"`
	// Seen is the UTC high-water wall-clock timestamp observed by the meter.
	// Omitted when zero or equal to Anchor.
	Seen time.Time `json:"seen,omitzero" yaml:"seen,omitempty"`
}

// Validate reports whether s is a well-formed version 1 MeterState.
func (s MeterState) Validate() error {
	if s.Version != MeterStateVersion {
		return fmt.Errorf("%w: unsupported meter state version %d (want %d)", ErrInvalidState, s.Version, MeterStateVersion)
	}
	if s.Value < 0 {
		return fmt.Errorf("%w: negative meter value %d", ErrInvalidState, s.Value)
	}
	anchor := normalizeTime(s.Anchor)
	seen := normalizeTime(s.Seen)
	if !anchor.IsZero() && !seen.IsZero() && seen.Before(anchor) {
		return fmt.Errorf("%w: meter seen %s precedes anchor %s", ErrInvalidState, seen.Format(time.RFC3339Nano), anchor.Format(time.RFC3339Nano))
	}
	return nil
}

// MarshalJSON encodes s deterministically with UTC timestamps and no monotonic
// readings. It returns an error if s fails Validate.
func (s MeterState) MarshalJSON() ([]byte, error) {
	if err := s.Validate(); err != nil {
		return nil, err
	}
	type plain MeterState
	return json.Marshal(plain(s.normalized()))
}

// UnmarshalJSON decodes a MeterState, refusing unknown fields, null values,
// trailing data and invalid states.
func (s *MeterState) UnmarshalJSON(data []byte) error {
	type plain MeterState
	var v plain
	if err := decodeStrictJSON(data, &v); err != nil {
		return err
	}
	next := MeterState(v).normalized()
	if err := next.Validate(); err != nil {
		return err
	}
	*s = next
	return nil
}

// MarshalYAML encodes s deterministically with fixed field order and UTC
// timestamps. It returns an error if s fails Validate.
func (s MeterState) MarshalYAML() (any, error) {
	if err := s.Validate(); err != nil {
		return nil, err
	}
	type plain MeterState
	return plain(s.normalized()), nil
}

// UnmarshalYAML decodes a MeterState from YAML, refusing unknown fields, null
// values and invalid states.
func (s *MeterState) UnmarshalYAML(n *yaml.Node) error {
	type plain MeterState
	var v plain
	if err := decodeStrictYAMLNode(n, &v); err != nil {
		return err
	}
	next := MeterState(v).normalized()
	if err := next.Validate(); err != nil {
		return err
	}
	*s = next
	return nil
}

func (s MeterState) normalized() MeterState {
	s.Anchor = normalizeTime(s.Anchor)
	s.Seen = normalizeTime(s.Seen)
	if !s.Anchor.IsZero() && s.Seen.Equal(s.Anchor) {
		s.Seen = time.Time{}
	}
	return s
}

// State returns m's persisted form (Version, Value, Anchor and, when later than
// Anchor, Seen) normalized to UTC without monotonic readings.
func (m *Meter) State() MeterState {
	if m == nil {
		return MeterState{Version: MeterStateVersion}
	}
	anchor := normalizeTime(m.Anchor)
	seen := normalizeTime(m.Seen)
	if !anchor.IsZero() && (seen.IsZero() || !seen.After(anchor)) {
		seen = time.Time{}
	}
	return MeterState{
		Version: MeterStateVersion,
		Value:   m.ValueNow,
		Anchor:  anchor,
		Seen:    seen,
	}
}

// Restore replaces m's persisted value, anchor and high-water Seen mark from s,
// keeping m.Max, m.Interval and m.Clock. If s is invalid, Restore returns an
// error wrapping ErrInvalidState and leaves m unchanged.
func (m *Meter) Restore(s MeterState) error {
	if m == nil {
		return fmt.Errorf("%w: nil meter", ErrInvalidState)
	}
	if err := s.Validate(); err != nil {
		return err
	}
	anchor := normalizeTime(s.Anchor)
	seen := normalizeTime(s.Seen)
	if seen.IsZero() {
		seen = anchor
	}
	m.ValueNow = s.Value
	m.Anchor = anchor
	m.Seen = seen
	return nil
}

// Value returns the meter value at now and advances its saved anchor and Seen
// high-water mark. While the meter is not refilling (at or above Max) the
// anchor follows now, so refilling starts when the value drops below Max. A
// clock rewind credits nothing and keeps both Anchor and Seen unchanged.
func (m *Meter) Value(now time.Time) int {
	if m == nil {
		return 0
	}
	now = resolveNow(now, m.Clock)
	m.Anchor = m.Anchor.Round(0)
	m.Seen = m.Seen.Round(0)
	if !m.Anchor.IsZero() && (m.Seen.IsZero() || m.Seen.Before(m.Anchor)) {
		m.Seen = m.Anchor
	}
	if now.IsZero() {
		return m.ValueNow
	}
	if m.Anchor.IsZero() {
		if !m.Seen.IsZero() && now.Before(m.Seen) {
			m.Anchor = m.Seen
			return m.ValueNow
		}
		m.Anchor = now
		m.Seen = now
		return m.ValueNow
	}
	eff := now
	if eff.Before(m.Seen) {
		eff = m.Seen
	} else {
		m.Seen = eff
	}
	if m.Interval <= 0 || m.ValueNow >= m.Max {
		m.Anchor = eff
		return m.ValueNow
	}
	need := int64(m.Max - m.ValueNow)
	units := int64(eff.Sub(m.Anchor) / m.Interval)
	if units >= need {
		m.ValueNow = m.Max
		m.Anchor = eff
	} else if units > 0 {
		m.ValueNow += int(units)
		m.Anchor = m.Anchor.Add(time.Duration(units) * m.Interval)
	}
	return m.ValueNow
}

// Spend removes n units after applying refill through now. It returns false
// when n is negative or exceeds the current value. Progress toward the next
// unit is kept when the meter was already refilling; spending from full or
// over-cap to below Max starts refilling from the high-water mark Seen.
func (m *Meter) Spend(n int, now time.Time) bool {
	if m == nil || n < 0 || n > m.Value(now) {
		return false
	}
	wasFull := m.ValueNow >= m.Max
	m.ValueNow -= n
	if wasFull && m.ValueNow < m.Max && !m.Seen.IsZero() {
		m.Anchor = m.Seen
	}
	return true
}

// Add grants n units after applying refill through now. It accepts values over
// Max (which pauses refilling) and returns the resulting value. Non-positive n
// leaves the value unchanged. Progress toward the next unit is kept while the
// value stays below Max; reaching or exceeding Max advances Anchor to Seen.
func (m *Meter) Add(n int, now time.Time) int {
	if m == nil {
		return 0
	}
	m.Value(now)
	if n <= 0 {
		return m.ValueNow
	}
	if m.ValueNow > 0 && n > math.MaxInt-m.ValueNow {
		m.ValueNow = math.MaxInt
	} else {
		m.ValueNow += n
	}
	if m.ValueNow >= m.Max && !m.Seen.IsZero() {
		m.Anchor = m.Seen
	}
	return m.ValueNow
}

// NextIn reports the time until the next refill unit at now, or zero when the
// meter is not refilling. On a rewound clock it reports the remaining interval
// from the high-water mark without crediting or regressing progress.
func (m Meter) NextIn(now time.Time) time.Duration {
	if m.Interval <= 0 || m.Value(now) >= m.Max {
		return 0
	}
	return m.nextInAfterValue()
}

// FullIn reports the time until the meter reaches Max at now, counting the
// progress already made toward the next unit.
func (m Meter) FullIn(now time.Time) time.Duration {
	v := m.Value(now)
	if v >= m.Max || m.Interval <= 0 {
		return 0
	}
	next := m.nextInAfterValue()
	remUnits := int64(m.Max - v - 1)
	if remUnits <= 0 {
		return next
	}
	maxRest := math.MaxInt64 - int64(next)
	if remUnits > maxRest/int64(m.Interval) {
		return math.MaxInt64
	}
	return next + time.Duration(remUnits)*m.Interval
}

func (m Meter) nextInAfterValue() time.Duration {
	if m.Seen.IsZero() || m.Anchor.IsZero() {
		return m.Interval
	}
	rem := m.Seen.Sub(m.Anchor) % m.Interval
	if rem < 0 {
		return m.Interval
	}
	return m.Interval - rem
}
