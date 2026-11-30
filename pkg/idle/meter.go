package idle

import "time"

// Meter refills whole units at Interval while Value is below Max. Value may
// exceed Max after Add, which pauses refilling until spending brings it down.
// Callers persist Value and Anchor together and pass the saved time to Value.
type Meter struct {
	// Max is the normal capacity at which refilling stops.
	Max int
	// Interval is the elapsed time required for one refill unit.
	Interval time.Duration
	// ValueNow is the persisted current value, including any over-cap grant.
	ValueNow int
	// Anchor is the last persisted point from which refill time is measured.
	Anchor time.Time
}

// Value returns the meter value at now and advances its saved anchor. While the meter is not refilling (at or above Max) the anchor follows now, so refilling starts when the value drops below Max. A clock rewind credits nothing and keeps the high-water anchor.
func (m *Meter) Value(now time.Time) int {
	if m == nil {
		return 0
	}
	now = now.Round(0)
	if m.Anchor.IsZero() {
		m.Anchor = now
		return m.ValueNow
	}
	if now.Before(m.Anchor) {
		return m.ValueNow
	}
	if m.Interval <= 0 || m.ValueNow >= m.Max {
		m.Anchor = now
		return m.ValueNow
	}
	units := int(now.Sub(m.Anchor) / m.Interval)
	if units > 0 {
		m.ValueNow += units
		if m.ValueNow >= m.Max {
			m.ValueNow = m.Max
			m.Anchor = now
		} else {
			m.Anchor = m.Anchor.Add(time.Duration(units) * m.Interval)
		}
	}
	return m.ValueNow
}

// Spend removes n units after applying refill through now. It returns false when n is negative or exceeds the current value. Progress toward the next unit is kept when the meter was already refilling.
func (m *Meter) Spend(n int, now time.Time) bool {
	if m == nil || n < 0 || n > m.Value(now) {
		return false
	}
	m.ValueNow -= n
	return true
}

// Add grants n units after applying refill through now. It accepts values over Max and returns the resulting value. Progress toward the next unit is kept while the value stays below Max.
func (m *Meter) Add(n int, now time.Time) int {
	if m == nil {
		return 0
	}
	m.Value(now)
	m.ValueNow += n
	return m.ValueNow
}

// NextIn reports the time until the next refill unit at now, or zero when the meter is not refilling.
func (m Meter) NextIn(now time.Time) time.Duration {
	if m.Interval <= 0 || m.Value(now) >= m.Max {
		return 0
	}
	rem := now.Round(0).Sub(m.Anchor) % m.Interval
	if rem < 0 {
		return m.Interval
	}
	return m.Interval - rem
}

// FullIn reports the time until the meter reaches Max at now, counting the progress already made toward the next unit.
func (m Meter) FullIn(now time.Time) time.Duration {
	v := m.Value(now)
	if v >= m.Max || m.Interval <= 0 {
		return 0
	}
	return m.NextIn(now) + time.Duration(m.Max-v-1)*m.Interval
}
