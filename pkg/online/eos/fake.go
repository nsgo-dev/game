package eos

import (
	"maps"
	"slices"
	"strings"
	"sync"
)

// StatIngest records one EOS Stats ingestion performed on FakeDriver.
type StatIngest struct {
	Stat   string
	Amount int32
}

// ProgressReport records one ProgressAchievement call performed on FakeDriver.
type ProgressReport struct {
	ID      string
	Percent float64
}

// ScoreSubmission records one SubmitScore call performed on FakeDriver.
type ScoreSubmission struct {
	Board string
	Score int64
}

// LeaderboardQuery records one QueryLeaderboard call performed on FakeDriver.
type LeaderboardQuery struct {
	Board   string
	Friends bool
	Limit   int
}

// FakeDriver is an in-process pure-Go Driver implementing Driver, AuthDriver, StatsDriver and RichPresenceDriver for deterministic unit tests without loading the EOS SDK shared library.
//
// Like the real EOS SDK, FakeDriver queues every operation's callback until Tick is called. All methods are safe for concurrent use.
type FakeDriver struct {
	mu sync.Mutex

	// Player returned by Login / LoginWithCredentials. Defaults to a non-empty test player when zero.
	Player Player

	// Optional errors injected for testing error paths.
	LoginErr       error
	UnlockErr      error
	ProgressErr    error
	IngestStatErr  error
	SubmitScoreErr error
	QueryErr       error
	PresenceErr    error

	// Recorded invocations.
	lastAuth    AuthCredentials
	loginCalls  int
	unlocks     []string
	progress    []ProgressReport
	ingests     []StatIngest
	statTotals  map[string]int32
	submissions []ScoreSubmission
	queries     []LeaderboardQuery
	presences   []PresenceUpdate
	clearCount  int
	tickCount   int
	closeCount  int

	// Seeded leaderboards and board -> stat mappings.
	globalBoards  map[string][]LeaderboardEntry
	friendsBoards map[string][]LeaderboardEntry
	boardStats    map[string]string
	pending       []func()
}

// NewFakeDriver returns a FakeDriver initialized with a default test player.
func NewFakeDriver() *FakeDriver {
	return &FakeDriver{
		Player: Player{
			ProductUserID: "puid-local-1",
			DisplayName:   "EpicTester",
			EpicAccountID: "eaid-local-1",
		},
		statTotals:    make(map[string]int32),
		globalBoards:  make(map[string][]LeaderboardEntry),
		friendsBoards: make(map[string][]LeaderboardEntry),
		boardStats:    make(map[string]string),
	}
}

// SeedLeaderboardDefinition links leaderboard boardID to backing EOS stat name so SubmitScore(statName, score) updates boardID automatically.
func (f *FakeDriver) SeedLeaderboardDefinition(boardID, statName string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.boardStats == nil {
		f.boardStats = make(map[string]string)
	}
	f.boardStats[boardID] = statName
}

// SeedLeaderboard seeds global or friends leaderboard entries returned by QueryLeaderboard.
func (f *FakeDriver) SeedLeaderboard(board string, friends bool, entries []LeaderboardEntry) {
	f.mu.Lock()
	defer f.mu.Unlock()
	cp := slices.Clone(entries)
	if friends {
		if f.friendsBoards == nil {
			f.friendsBoards = make(map[string][]LeaderboardEntry)
		}
		f.friendsBoards[board] = cp
		return
	}
	if f.globalBoards == nil {
		f.globalBoards = make(map[string][]LeaderboardEntry)
	}
	f.globalBoards[board] = cp
}

// LastAuth returns the most recent credentials passed to Login or LoginWithCredentials.
func (f *FakeDriver) LastAuth() AuthCredentials {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.lastAuth
}

// LoginCalls returns the number of login attempts received.
func (f *FakeDriver) LoginCalls() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.loginCalls
}

// Unlocks returns a copy of achievement IDs passed to UnlockAchievement.
func (f *FakeDriver) Unlocks() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.unlocks)
}

// ProgressReports returns a copy of ProgressAchievement calls.
func (f *FakeDriver) ProgressReports() []ProgressReport {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.progress)
}

// StatIngests returns a copy of IngestStat calls.
func (f *FakeDriver) StatIngests() []StatIngest {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.ingests)
}

// StatTotal returns the cumulative ingested value for stat.
func (f *FakeDriver) StatTotal(stat string) int32 {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.statTotals[stat]
}

// ScoreSubmissions returns a copy of SubmitScore calls.
func (f *FakeDriver) ScoreSubmissions() []ScoreSubmission {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.submissions)
}

// LeaderboardQueries returns a copy of QueryLeaderboard calls.
func (f *FakeDriver) LeaderboardQueries() []LeaderboardQuery {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.queries)
}

// Presences returns a copy of all presence updates published to the driver.
func (f *FakeDriver) Presences() []PresenceUpdate {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]PresenceUpdate, len(f.presences))
	for i, u := range f.presences {
		out[i] = u.Clone()
	}
	return out
}

// ClearPresenceCount returns how many times ClearPresence was called.
func (f *FakeDriver) ClearPresenceCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.clearCount
}

// TickCount returns how many times Tick was called.
func (f *FakeDriver) TickCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.tickCount
}

// CloseCount returns how many times Close was called.
func (f *FakeDriver) CloseCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.closeCount
}

// PendingCount returns the number of queued callbacks awaiting Tick.
func (f *FakeDriver) PendingCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.pending)
}

func (f *FakeDriver) enqueueLocked(fn func()) {
	f.pending = append(f.pending, fn)
}

// Login implements Driver for exchange-code authentication.
func (f *FakeDriver) Login(exchangeCode string, done func(Player, error)) {
	f.LoginWithCredentials(AuthCredentials{Type: AuthExchangeCode, Token: exchangeCode}, done)
}

// LoginWithCredentials implements AuthDriver for both exchange-code and developer auth tool logins.
func (f *FakeDriver) LoginWithCredentials(creds AuthCredentials, done func(Player, error)) {
	f.mu.Lock()
	f.lastAuth = creds
	f.loginCalls++
	player := f.Player
	err := f.LoginErr
	f.enqueueLocked(func() {
		if err != nil {
			done(Player{}, err)
			return
		}
		done(player, nil)
	})
	f.mu.Unlock()
}

// UnlockAchievement implements Driver.
func (f *FakeDriver) UnlockAchievement(id string, done func(error)) {
	f.mu.Lock()
	f.unlocks = append(f.unlocks, id)
	err := f.UnlockErr
	f.enqueueLocked(func() { done(err) })
	f.mu.Unlock()
}

// ProgressAchievement implements Driver.
func (f *FakeDriver) ProgressAchievement(id string, percent float64, done func(error)) {
	f.mu.Lock()
	f.progress = append(f.progress, ProgressReport{ID: id, Percent: percent})
	err := f.ProgressErr
	f.enqueueLocked(func() { done(err) })
	f.mu.Unlock()
}

// IngestStat implements StatsDriver.
func (f *FakeDriver) IngestStat(stat string, amount int32, done func(error)) {
	f.mu.Lock()
	f.ingests = append(f.ingests, StatIngest{Stat: stat, Amount: amount})
	if f.IngestStatErr == nil {
		if f.statTotals == nil {
			f.statTotals = make(map[string]int32)
		}
		f.statTotals[stat] += amount
	}
	err := f.IngestStatErr
	f.enqueueLocked(func() { done(err) })
	f.mu.Unlock()
}

// SubmitScore implements Driver, recording the submission and updating matching global and friends leaderboard rows when SubmitScoreErr is nil.
func (f *FakeDriver) SubmitScore(board string, score int64, done func(error)) {
	f.mu.Lock()
	f.submissions = append(f.submissions, ScoreSubmission{Board: board, Score: score})
	err := f.SubmitScoreErr
	if err == nil {
		targetBoards := f.boardsForStatLocked(board)
		for _, b := range targetBoards {
			f.upsertScoreLocked(b, false, score)
			f.upsertScoreLocked(b, true, score)
		}
	}
	f.enqueueLocked(func() { done(err) })
	f.mu.Unlock()
}

func (f *FakeDriver) boardsForStatLocked(boardOrStat string) []string {
	var out []string
	for b, stat := range f.boardStats {
		if stat == boardOrStat || b == boardOrStat {
			out = append(out, b)
		}
	}
	if !slices.Contains(out, boardOrStat) {
		out = append(out, boardOrStat)
	}
	slices.Sort(out)
	return out
}

func (f *FakeDriver) upsertScoreLocked(board string, friends bool, score int64) {
	m := f.globalBoards
	if friends {
		m = f.friendsBoards
	}
	if m == nil {
		m = make(map[string][]LeaderboardEntry)
		if friends {
			f.friendsBoards = m
		} else {
			f.globalBoards = m
		}
	}
	rows := slices.Clone(m[board])
	uid := f.Player.ProductUserID
	display := f.Player.DisplayName
	updated := false
	for i := range rows {
		if rows[i].UserID == uid {
			if score > rows[i].Score {
				rows[i].Score = score
			}
			if display != "" {
				rows[i].Display = display
			}
			updated = true
			break
		}
	}
	if !updated && uid != "" {
		rows = append(rows, LeaderboardEntry{
			UserID:  uid,
			Display: display,
			Score:   score,
		})
	}
	slices.SortStableFunc(rows, func(a, b LeaderboardEntry) int {
		if a.Score != b.Score {
			if a.Score > b.Score {
				return -1
			}
			return 1
		}
		return strings.Compare(a.UserID, b.UserID)
	})
	for i := range rows {
		rows[i].Rank = i + 1
	}
	m[board] = rows
}

// QueryLeaderboard implements Driver.
func (f *FakeDriver) QueryLeaderboard(board string, friends bool, limit int, done func([]LeaderboardEntry, error)) {
	f.mu.Lock()
	f.queries = append(f.queries, LeaderboardQuery{Board: board, Friends: friends, Limit: limit})
	err := f.QueryErr
	var rows []LeaderboardEntry
	if err == nil {
		src := f.globalBoards[board]
		if friends {
			src = f.friendsBoards[board]
		}
		n := min(len(src), limit)
		rows = slices.Clone(src[:n])
	}
	f.enqueueLocked(func() { done(rows, err) })
	f.mu.Unlock()
}

// SetPresence implements Driver.
func (f *FakeDriver) SetPresence(details, status string, done func(error)) {
	richText := status
	if details != "" && status != "" {
		richText = details + " - " + status
	} else if details != "" {
		richText = details
	}
	f.SetRichPresence(PresenceUpdate{RichText: richText}, done)
}

// SetRichPresence implements RichPresenceDriver.
func (f *FakeDriver) SetRichPresence(update PresenceUpdate, done func(error)) {
	f.mu.Lock()
	u := update.Clone()
	if u.Data != nil {
		u.Data = maps.Clone(u.Data)
	}
	f.presences = append(f.presences, u)
	err := f.PresenceErr
	f.enqueueLocked(func() { done(err) })
	f.mu.Unlock()
}

// ClearPresence implements RichPresenceDriver.
func (f *FakeDriver) ClearPresence(done func(error)) {
	f.mu.Lock()
	f.clearCount++
	err := f.PresenceErr
	f.enqueueLocked(func() { done(err) })
	f.mu.Unlock()
}

// Tick implements Driver, dispatching all callbacks queued before Tick began.
func (f *FakeDriver) Tick() {
	f.mu.Lock()
	f.tickCount++
	pending := f.pending
	f.pending = nil
	f.mu.Unlock()
	for _, fn := range pending {
		fn()
	}
}

// Close implements Driver.
func (f *FakeDriver) Close() error {
	f.mu.Lock()
	f.closeCount++
	f.mu.Unlock()
	return nil
}
