package selfhost

import (
	"errors"
	"sort"
	"sync"
	"time"
)

var (
	// ErrTournamentClosed reports a join or submission outside an open round, or a submission from an account that has not joined a tournament that requires it.
	ErrTournamentClosed = errors.New("selfhost: tournament closed")
	// ErrTournamentFull reports a join once MaxEntrants accounts have joined.
	ErrTournamentFull = errors.New("selfhost: tournament full")
	// ErrAttemptsExceeded reports a submission once the account has used MaxAttempts submissions in the round.
	ErrAttemptsExceeded = errors.New("selfhost: tournament attempts exceeded")
)

// TournamentConfig declares a tournament: its name and category, the time it opens and closes (a zero End never closes), the length of a round (zero for one round over the whole tournament), the most entrants and score attempts per account in each round (zero for no limit), and whether an account must Join before it submits.
type TournamentConfig struct {
	Name, Category           string
	Start, End               time.Time
	Duration                 time.Duration
	MaxEntrants, MaxAttempts int
	JoinRequired             bool
}

// TournamentRound is one round of a tournament: its number from 1 and the times it starts and ends. The last round ends at the tournament's End even when that cuts it short; a round of a tournament with no End and no Duration has a zero End and never ends.
type TournamentRound struct {
	Number     int
	Start, End time.Time
}

// Tournament runs a TournamentConfig's rounds in memory, keeping each account's best score and attempt count per round. OnRoundEnd, when set, receives each round's ranked entries once, in round order, when EndRound settles it; it runs without the tournament's lock held, so it may call the tournament. It is safe for concurrent use.
type Tournament struct {
	mu       sync.Mutex
	cfg      TournamentConfig
	entrants map[string]bool
	// rounds holds the scores and attempts of each round not yet settled, by round number.
	rounds map[int]*tournamentRoundState
	// settled is the highest round number EndRound has settled; rounds settle in order.
	settled    int
	OnRoundEnd func(TournamentRound, []Entry)
}

type tournamentRoundState struct {
	attempts map[string]int
	scores   map[string]int64
}

// NewTournament returns a tournament for cfg with no entrants.
func NewTournament(cfg TournamentConfig) *Tournament {
	return &Tournament{cfg: cfg, entrants: map[string]bool{}, rounds: map[int]*tournamentRoundState{}}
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
	return t.roundNumber(int(now.Sub(t.cfg.Start)/t.cfg.Duration) + 1), true
}

// roundNumber returns round n, from 1, of a tournament with a Duration, its end clipped to the tournament's End.
func (t *Tournament) roundNumber(n int) TournamentRound {
	st := t.cfg.Start.Add(time.Duration(n-1) * t.cfg.Duration)
	end := st.Add(t.cfg.Duration)
	if !t.cfg.End.IsZero() && end.After(t.cfg.End) {
		end = t.cfg.End
	}
	return TournamentRound{Number: n, Start: st, End: end}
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
	if r.Number <= t.settled {
		// EndRound already settled this round from a later clock reading.
		return ErrTournamentClosed
	}
	st := t.rounds[r.Number]
	if st == nil {
		st = &tournamentRoundState{attempts: map[string]int{}, scores: map[string]int64{}}
		t.rounds[r.Number] = st
	}
	if t.cfg.MaxAttempts > 0 && st.attempts[account] >= t.cfg.MaxAttempts {
		return ErrAttemptsExceeded
	}
	st.attempts[account]++
	if old, ok := st.scores[account]; !ok || score > old {
		st.scores[account] = score
	}
	return nil
}

// EndRound settles, once each and in order, every round that has ended by now, and passes each one's entries, ranked by score from highest with ties by account, to OnRoundEnd. A round no account submitted to is settled with no entries.
func (t *Tournament) EndRound(now time.Time) {
	type settledRound struct {
		round   TournamentRound
		entries []Entry
	}
	var done []settledRound
	t.mu.Lock()
	for {
		n := t.settled + 1
		var r TournamentRound
		if t.cfg.Duration <= 0 {
			if n > 1 {
				break
			}
			r = TournamentRound{Number: 1, Start: t.cfg.Start, End: t.cfg.End}
		} else {
			r = t.roundNumber(n)
			if !t.cfg.End.IsZero() && !r.Start.Before(t.cfg.End) {
				break
			}
		}
		if r.End.IsZero() || now.Before(r.End) {
			break
		}
		t.settled = n
		done = append(done, settledRound{round: r, entries: t.rankRound(t.rounds[n])})
		delete(t.rounds, n)
	}
	t.mu.Unlock()
	if t.OnRoundEnd == nil {
		return
	}
	for _, d := range done {
		t.OnRoundEnd(d.round, d.entries)
	}
}

// rankRound returns st's entries ranked by score from highest, ties by account.
func (t *Tournament) rankRound(st *tournamentRoundState) []Entry {
	if st == nil {
		return []Entry{}
	}
	rows := make([]Entry, 0, len(st.scores))
	for a, s := range st.scores {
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
	return rows
}

// Entrants returns how many accounts have joined.
func (t *Tournament) Entrants() int { t.mu.Lock(); defer t.mu.Unlock(); return len(t.entrants) }
