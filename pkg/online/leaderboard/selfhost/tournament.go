package selfhost

import (
	"errors"
	"sort"
	"sync"
	"time"
)

var ErrTournamentClosed = errors.New("selfhost: tournament closed")
var ErrTournamentFull = errors.New("selfhost: tournament full")
var ErrAttemptsExceeded = errors.New("selfhost: tournament attempts exceeded")

// TournamentConfig declares a tournament: its name and category, the time it opens and closes (a zero End never closes), the length of a round (zero for one round over the whole tournament), the most entrants and score attempts per account (zero for no limit), and whether an account must Join before it submits.
type TournamentConfig struct {
	Name, Category           string
	Start, End               time.Time
	Duration                 time.Duration
	MaxEntrants, MaxAttempts int
	JoinRequired             bool
}

// TournamentRound is one round of a tournament: its number from 1 and the times it starts and ends.
type TournamentRound struct {
	Number     int
	Start, End time.Time
}

// Tournament runs a TournamentConfig's rounds in memory, keeping each account's best score. OnRoundEnd, when set, receives a round's ranked entries once EndRound closes it. It is safe for concurrent use.
type Tournament struct {
	mu         sync.Mutex
	cfg        TournamentConfig
	entrants   map[string]bool
	attempts   map[string]int
	scores     map[string]int64
	round      int
	ended      map[int]bool
	OnRoundEnd func(TournamentRound, []Entry)
}

// NewTournament returns a tournament for cfg with no entrants.
func NewTournament(cfg TournamentConfig) *Tournament {
	return &Tournament{cfg: cfg, entrants: map[string]bool{}, attempts: map[string]int{}, scores: map[string]int64{}, ended: map[int]bool{}}
}

// Config returns the tournament's configuration.
func (t *Tournament) Config() TournamentConfig { return t.cfg }

// Round returns the round open at now, and false before the tournament opens or once it has closed.
func (t *Tournament) Round(now time.Time) (TournamentRound, bool) {
	if now.Before(t.cfg.Start) || (!t.cfg.End.IsZero() && !now.Before(t.cfg.End)) {
		return TournamentRound{}, false
	}
	if t.cfg.Duration <= 0 {
		return TournamentRound{Number: 1, Start: t.cfg.Start, End: t.cfg.End}, true
	}
	n := int(now.Sub(t.cfg.Start) / t.cfg.Duration)
	st := t.cfg.Start.Add(time.Duration(n) * t.cfg.Duration)
	return TournamentRound{Number: n + 1, Start: st, End: st.Add(t.cfg.Duration)}, true
}

// Join enters account in the tournament; joining again does nothing. It returns ErrTournamentClosed when no round is open at now and ErrTournamentFull when MaxEntrants accounts have joined.
func (t *Tournament) Join(account string, now time.Time) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	if _, ok := t.Round(now); !ok {
		return ErrTournamentClosed
	}
	if t.entrants[account] {
		return nil
	}
	if t.cfg.MaxEntrants > 0 && len(t.entrants) >= t.cfg.MaxEntrants {
		return ErrTournamentFull
	}
	t.entrants[account] = true
	return nil
}

// Submit records score for account at now, keeping the account's best. It returns ErrTournamentClosed when no round is open or the account has not joined a tournament that requires it, and ErrAttemptsExceeded once the account has used MaxAttempts submissions.
func (t *Tournament) Submit(account string, score int64, now time.Time) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	r, ok := t.Round(now)
	if !ok {
		return ErrTournamentClosed
	}
	if t.cfg.JoinRequired && !t.entrants[account] {
		return ErrTournamentClosed
	}
	if t.cfg.MaxAttempts > 0 && t.attempts[account] >= t.cfg.MaxAttempts {
		return ErrAttemptsExceeded
	}
	t.attempts[account]++
	if old, ok := t.scores[account]; !ok || score > old {
		t.scores[account] = score
	}
	_ = r
	return nil
}

// EndRound closes the round that ended at or before now, once, and passes its entries, ranked by score from highest with ties by account, to OnRoundEnd.
func (t *Tournament) EndRound(now time.Time) {
	t.mu.Lock()
	defer t.mu.Unlock()
	r, ok := t.Round(now.Add(-time.Nanosecond))
	if !ok || t.ended[r.Number] {
		return
	}
	if now.Before(r.End) {
		return
	}
	t.ended[r.Number] = true
	rows := make([]Entry, 0, len(t.scores))
	for a, s := range t.scores {
		rows = append(rows, Entry{Account: a, Score: s})
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].Score != rows[j].Score {
			return rows[i].Score > rows[j].Score
		}
		return rows[i].Account < rows[j].Account
	})
	for i := range rows {
		rows[i].Rank = i + 1
	}
	if t.OnRoundEnd != nil {
		t.OnRoundEnd(r, rows)
	}
}

// Entrants returns how many accounts have joined.
func (t *Tournament) Entrants() int { t.mu.Lock(); defer t.mu.Unlock(); return len(t.entrants) }
