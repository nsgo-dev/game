package analytics

import (
	"cmp"
	"slices"
	"time"
)

// Session summarizes one play session derived solely from the Session IDs of
// ingested events, avoiding fragile client-emitted session_end hooks.
type Session struct {
	Install    string
	Session    string
	Account    string
	Start      time.Time
	End        time.Time
	Duration   time.Duration
	EventCount int
	AppVersion string
	Platform   string
	Locale     string
}

type sessionKey struct {
	install string
	session string
}

// DeriveSessions groups records by (Install, Session) and computes each
// session's start time, end time, duration and event count in deterministic
// order (by Start, then Install, then Session). Records without a Session ID
// are ignored.
func DeriveSessions(records []Record) []Session {
	grouped := make(map[sessionKey]*Session)
	for _, r := range records {
		if r.Session == "" {
			continue
		}
		k := sessionKey{install: r.Install, session: r.Session}
		t := r.Time.UTC()
		s, ok := grouped[k]
		if !ok {
			grouped[k] = &Session{
				Install:    r.Install,
				Session:    r.Session,
				Account:    r.Account,
				Start:      t,
				End:        t,
				EventCount: 1,
				AppVersion: r.AppVersion,
				Platform:   r.Platform,
				Locale:     r.Locale,
			}
			continue
		}
		s.EventCount++
		if t.Before(s.Start) {
			s.Start = t
		}
		if t.After(s.End) {
			s.End = t
		}
		if s.Account == "" && r.Account != "" {
			s.Account = r.Account
		}
		if s.AppVersion == "" && r.AppVersion != "" {
			s.AppVersion = r.AppVersion
		}
		if s.Platform == "" && r.Platform != "" {
			s.Platform = r.Platform
		}
		if s.Locale == "" && r.Locale != "" {
			s.Locale = r.Locale
		}
	}

	sessions := make([]Session, 0, len(grouped))
	for _, s := range grouped {
		s.Duration = s.End.Sub(s.Start)
		sessions = append(sessions, *s)
	}
	slices.SortFunc(sessions, func(a, b Session) int {
		if c := a.Start.Compare(b.Start); c != 0 {
			return c
		}
		if c := cmp.Compare(a.Install, b.Install); c != 0 {
			return c
		}
		return cmp.Compare(a.Session, b.Session)
	})
	return sessions
}

// DeriveSessionEvents derives EventSessionStart ("session_start") and
// EventSessionEnd ("session_end") records from records' Session IDs.
// Each session produces a session_start record at Session.Start and a
// session_end record at Session.End carrying duration_ms and event_count.
func DeriveSessionEvents(records []Record) []Record {
	sessions := DeriveSessions(records)
	out := make([]Record, 0, len(sessions)*2)
	for _, s := range sessions {
		out = append(out, Record{
			V:          RecordVersion,
			ReceivedAt: s.Start,
			Account:    s.Account,
			Source:     SourceServer,
			Event: Event{
				Name:       EventSessionStart,
				Time:       s.Start,
				Install:    s.Install,
				Session:    s.Session,
				AppVersion: s.AppVersion,
				Platform:   s.Platform,
				Locale:     s.Locale,
			},
		})
		out = append(out, Record{
			V:          RecordVersion,
			ReceivedAt: s.End,
			Account:    s.Account,
			Source:     SourceServer,
			Event: Event{
				Name: EventSessionEnd,
				Properties: map[string]any{
					"duration_ms": s.Duration.Milliseconds(),
					"event_count": s.EventCount,
				},
				Time:       s.End,
				Install:    s.Install,
				Session:    s.Session,
				AppVersion: s.AppVersion,
				Platform:   s.Platform,
				Locale:     s.Locale,
			},
		})
	}
	return out
}
