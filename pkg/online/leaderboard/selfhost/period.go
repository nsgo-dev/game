package selfhost

import (
	"slices"
	"sort"
	"time"
)

// AllTimePeriod is the ID of an all-time board's only period.
const AllTimePeriod = "all"

// periodLayout is the form of a daily or weekly board's period ID: the UTC date the period starts on.
const periodLayout = "2006-01-02"

// monthLayout is the form of a monthly board's period ID: the UTC month.
const monthLayout = "2006-01"

// Period is one stretch of a board between resets.
type Period struct {
	// ID names the period: AllTimePeriod for an all-time board, otherwise the UTC date it starts on, such as "2026-11-23".
	ID string
	// Start is when the period starts; zero for an all-time board.
	Start time.Time
	// End is when the next period starts; zero for an all-time board.
	End time.Time
}

// length returns the length of the board's periods, or 0 for an all-time board.
func (b Board) length() time.Duration {
	switch b.Reset {
	case Daily:
		return 24 * time.Hour
	case Weekly:
		return 7 * 24 * time.Hour
	case Monthly:
		return 0
	}
	return 0
}

// periodAt returns the board's period that holds t.
func (b Board) periodAt(t time.Time) Period {
	if b.Reset == AllTime {
		return Period{ID: AllTimePeriod}
	}
	t = t.UTC()
	if b.Reset == Monthly {
		start := time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, time.UTC)
		return Period{ID: start.Format(monthLayout), Start: start, End: start.AddDate(0, 1, 0)}
	}
	start := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
	if b.Reset == Weekly {
		back := (int(start.Weekday()) - int(b.weekStart()) + 7) % 7
		start = start.AddDate(0, 0, -back)
	}
	return b.periodStarting(start)
}

// periodStarting returns the resetting board's period that starts at start.
func (b Board) periodStarting(start time.Time) Period {
	return Period{ID: start.Format(periodLayout), Start: start, End: start.Add(b.length())}
}

// previous returns the period k periods before p on a resetting board.
func (b Board) previous(p Period, k int) Period {
	if b.Reset == Monthly {
		return b.periodAt(p.Start.AddDate(0, -k, 0))
	}
	return b.periodStarting(p.Start.Add(-time.Duration(k) * b.length()))
}

// aligned returns the board's period with ID id, and reports whether id names one: AllTimePeriod on an all-time board, otherwise a date a period starts on under the board's reset and weekStart. A period stored under another reset or weekStart does not align.
func (b Board) aligned(id string) (Period, bool) {
	if b.Reset == AllTime {
		return Period{ID: AllTimePeriod}, id == AllTimePeriod
	}
	layout := periodLayout
	if b.Reset == Monthly {
		layout = monthLayout
	}
	start, err := time.Parse(layout, id)
	if err != nil {
		return Period{}, false
	}
	p := b.periodAt(start)
	return p, p.ID == id
}

// The methods below are the board's periods with its manual resets: a reset at r ends the period in force at r and begins one with ID resetPeriodID(r) that runs to the end of the period the board's reset would have ended anyway. All-time boards have no manual resets. b.mu must be held.

// periodAt returns the board's period that holds t.
func (b *board) periodAt(t time.Time) Period {
	p := b.def.periodAt(t)
	if len(b.resets) == 0 || b.def.Reset == AllTime {
		return p
	}
	// i is the first reset after t.
	i := sort.Search(len(b.resets), func(i int) bool { return b.resets[i].After(t) })
	if i > 0 && !b.resets[i-1].Before(p.Start) {
		r := b.resets[i-1]
		p = Period{ID: resetPeriodID(r), Start: r, End: p.End}
	}
	if i < len(b.resets) && b.resets[i].Before(p.End) {
		p.End = b.resets[i]
	}
	return p
}

// previous returns the period k periods before p.
func (b *board) previous(p Period, k int) Period {
	if len(b.resets) == 0 {
		return b.def.previous(p, k)
	}
	for ; k > 0; k-- {
		p = b.periodAt(p.Start.Add(-time.Nanosecond))
	}
	return p
}

// oldestKept returns the start of the earliest period the board keeps readable while cur is its current period.
func (b *board) oldestKept(cur Period) time.Time {
	return b.previous(cur, b.def.keep()).Start
}

// aligned returns the board's period with ID id, and reports whether id names one: one the board's reset and weekStart begin, or one a manual reset of the board began.
func (b *board) aligned(id string) (Period, bool) {
	if b.def.Reset != AllTime {
		if r, ok := parseResetPeriodID(id); ok {
			if _, found := slices.BinarySearchFunc(b.resets, r, time.Time.Compare); found {
				return b.periodAt(r), true
			}
			return Period{}, false
		}
	}
	p, ok := b.def.aligned(id)
	if !ok || len(b.resets) == 0 || b.def.Reset == AllTime {
		return p, ok
	}
	// A manual reset may have cut the period short, or, at its very start, replaced it.
	q := b.periodAt(p.Start)
	return q, q.ID == id
}

// readable returns the period of the board that query names, given the current period: "" or "current", "previous", or a period ID still kept. It reports false when the board has no such period, or no longer keeps it.
func (b *board) readable(query string, cur Period) (Period, bool) {
	switch query {
	case "", "current", cur.ID:
		return cur, true
	case "previous":
		if b.def.Reset == AllTime {
			return Period{}, false
		}
		return b.previous(cur, 1), true
	}
	if b.def.Reset == AllTime {
		return Period{}, false
	}
	p, ok := b.aligned(query)
	if !ok || !p.Start.Before(cur.Start) || p.Start.Before(b.oldestKept(cur)) {
		return Period{}, false
	}
	return p, true
}

// expired reports whether id names a period of the board that starts before oldest, the start of the earliest period the board keeps. Only such a period may be dropped from the store: one that does not align, or one later than the current period because the clock was behind, is left alone.
func (b *board) expired(id string, oldest time.Time) bool {
	if b.def.Reset == AllTime {
		return false
	}
	p, ok := b.aligned(id)
	return ok && p.Start.Before(oldest)
}
