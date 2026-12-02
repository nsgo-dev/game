package selfhost

import (
	"context"
	"encoding/json"
	"slices"
	"sort"
	"sync"
	"time"
)

// RankSubmission is one validated score for a Ranker to record in a board's period.
type RankSubmission struct {
	// Board declares the board's name, sort order and update operator.
	Board Board
	// Period is the period's ID.
	Period string
	// Account is the account ID.
	Account string
	// Score is the submitted score (or delta on an increment or decrement board).
	Score int64
	// Subscore breaks ties between equal scores, with higher values ranked first.
	Subscore int64
	// Metadata is a JSON payload stored with the resulting entry.
	Metadata json.RawMessage
	// Achieved is when the score was submitted; earlier achievements break ties.
	Achieved time.Time
}

// RankResult is the outcome of Ranker.Submit.
type RankResult struct {
	// Entry is the account's entry after the submission, at its rank as the account sees the period.
	Entry Entry
	// Total is how many entries the account sees in the period.
	Total int
	// Improved reports whether the submission updated or inserted the account's entry.
	Improved bool
}

// RankFilter selects which entries a Ranker query sees.
//
// With the zero value, active hidden accounts are excluded. Setting Viewer lets
// that account still see its own entry at its rank among visible accounts.
// Setting IncludeHidden includes every entry regardless of hiding (for operator
// routes). Now is the instant at which temporary hidings (Hidden.Until) are
// evaluated; when Now is zero, every hiding is treated as active.
type RankFilter struct {
	Viewer        string
	IncludeHidden bool
	Now           time.Time
}

// Ranker stores and ranks leaderboard entries across periods.
//
// Implementations must rank entries by better score (highest first for
// Descending, lowest first for Ascending), then higher subscore, then earlier
// achievement time, then smaller account ID in UTF-8 byte order, so no two
// entries share a rank. Implementations must be safe for concurrent use; a
// multi-process implementation (such as selfhost/sqlstore) must preserve the
// best score and atomic increments across processes.
type Ranker interface {
	// Submit records sub in sub.Board's sub.Period according to sub.Board.Operator
	// and sub.Board.Order. On a best board (OperatorBest or empty) it inserts the
	// entry or replaces it only when sub.Score is strictly better, or equal with a
	// strictly higher subscore; otherwise the stored entry stays unchanged and
	// Improved is false. On a set board it replaces the entry. On an increment or
	// decrement board it adds or subtracts sub.Score from the existing score (or
	// starts at sub.Score when the account has no entry yet), returning
	// ErrScoreOutOfRange if the result would fall outside [-MaxSafeScore, MaxSafeScore].
	//
	// The returned Entry and Total reflect the period as sub.Account sees it at
	// sub.Achieved (excluding other active hidden accounts, keeping sub.Account).
	Submit(ctx context.Context, sub RankSubmission) (RankResult, error)

	// Top returns up to limit entries from 1-based rank offset+1 onward in rank
	// order, together with the total visible entries in the period.
	Top(ctx context.Context, board Board, period string, offset, limit int, filter RankFilter) ([]Entry, int, error)

	// Around returns account's entry with up to radius entries on each side in rank
	// order, together with the total visible entries in the period. Near either end
	// the window shifts so it still holds up to 2*radius+1 entries when the period
	// has that many. It returns ErrNotRanked when account has no visible entry.
	Around(ctx context.Context, board Board, period, account string, radius int, filter RankFilter) ([]Entry, int, error)

	// Rank returns account's entry at its 1-based rank in the period, or
	// ErrNotRanked when account has no visible entry.
	Rank(ctx context.Context, board Board, period, account string, filter RankFilter) (Entry, error)

	// Friends returns the visible entries of accounts in rank order, each carrying
	// its 1-based rank on the whole period, together with the total visible entries.
	// Duplicate and unranked accounts are ignored.
	Friends(ctx context.Context, board Board, period string, accounts []string, filter RankFilter) ([]Entry, int, error)

	// Total returns the number of visible entries in the period.
	Total(ctx context.Context, board Board, period string, filter RankFilter) (int, error)

	// DropPeriod removes every entry of board in period and returns how many were
	// removed.
	DropPeriod(ctx context.Context, board, period string) (int, error)
}

// periodLister is an optional Ranker capability for discovering which periods
// hold entries without loading every record into memory.
type periodLister interface {
	Periods(ctx context.Context, board string) ([][2]string, error)
}

// adminQueryStore is an optional Ranker capability for reading operator state
// (account records, hidden accounts, manual resets) directly from shared storage
// so multiple processes see operator changes without restarting.
type adminQueryStore interface {
	AccountRecords(ctx context.Context, board, period, account string) ([]Record, error)
	Hidden(ctx context.Context, board string, now time.Time) ([]Hidden, error)
	GetHidden(ctx context.Context, board, account string) (Hidden, bool, error)
	Resets(ctx context.Context, board string) ([]time.Time, error)
}

// memBoard holds one board's in-process skip lists and hidden accounts.
type memBoard struct {
	mu      sync.RWMutex
	periods map[string]*index
	hidden  map[string]Hidden
}

// MemoryRanker is the in-process Ranker backed by an order-statistic skip list
// per board period and an optional persistence Store (such as NewMemoryStore or
// OpenFileStore). It is safe for concurrent use.
type MemoryRanker struct {
	store  Store
	mu     sync.RWMutex
	boards map[string]*memBoard
}

var _ Ranker = (*MemoryRanker)(nil)

// NewMemoryRanker returns an in-process Ranker. When store is non-nil, writes
// persist through store before updating the in-memory index so a failed save
// leaves the board unchanged.
func NewMemoryRanker(store Store) *MemoryRanker {
	return &MemoryRanker{store: store, boards: map[string]*memBoard{}}
}

func (r *MemoryRanker) board(name string) *memBoard {
	r.mu.RLock()
	mb := r.boards[name]
	r.mu.RUnlock()
	if mb != nil {
		return mb
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if mb = r.boards[name]; mb == nil {
		mb = &memBoard{periods: map[string]*index{}, hidden: map[string]Hidden{}}
		r.boards[name] = mb
	}
	return mb
}

func (r *MemoryRanker) peekBoard(name string) *memBoard {
	r.mu.RLock()
	mb := r.boards[name]
	r.mu.RUnlock()
	return mb
}

// loadRecord inserts a record loaded from the backing store into the in-memory index.
func (r *MemoryRanker) loadRecord(def Board, rec Record) {
	mb := r.board(def.Name)
	mb.mu.Lock()
	defer mb.mu.Unlock()
	idx := mb.periods[rec.Period]
	if idx == nil {
		idx = newIndex(def.Order)
		mb.periods[rec.Period] = idx
	}
	idx.set(entry{account: rec.Account, score: rec.Score, subscore: rec.Subscore, metadata: string(rec.Metadata), achieved: rec.Achieved.UnixNano()})
}

// loadHidden places a hiding loaded from the backing store into memory without re-saving it.
func (r *MemoryRanker) loadHidden(h Hidden) {
	mb := r.board(h.Board)
	mb.mu.Lock()
	defer mb.mu.Unlock()
	mb.hidden[h.Account] = h
}

// Submit records sub in sub.Board's sub.Period.
func (r *MemoryRanker) Submit(ctx context.Context, sub RankSubmission) (RankResult, error) {
	if err := ctx.Err(); err != nil {
		return RankResult{}, err
	}
	if (sub.Board.Operator == OperatorIncrement || sub.Board.Operator == OperatorDecrement) && (sub.Score < 0 || sub.Score > MaxSafeScore) {
		return RankResult{}, ErrScoreOutOfRange
	}
	mb := r.board(sub.Board.Name)
	mb.mu.Lock()
	defer mb.mu.Unlock()

	idx := mb.periods[sub.Period]
	if idx == nil {
		idx = newIndex(sub.Board.Order)
	}
	filter := RankFilter{Viewer: sub.Account, Now: sub.Achieved}
	old, ok := idx.get(sub.Account)
	newScore, overflow := sub.Board.applyScore(sub.Score, old, ok)
	if overflow {
		return RankResult{}, ErrScoreOutOfRange
	}
	if ok && !sub.Board.replaces(newScore, sub.Subscore, old) {
		v := newView(idx, mb.hidden, filter)
		e, _ := v.get(sub.Account)
		return RankResult{Entry: e, Total: v.total()}, nil
	}
	achieved := sub.Achieved.UTC()
	e := entry{
		account:  sub.Account,
		score:    newScore,
		subscore: sub.Subscore,
		metadata: string(sub.Metadata),
		achieved: achieved.UnixNano(),
	}
	if r.store != nil {
		var meta json.RawMessage
		if len(sub.Metadata) > 0 {
			meta = append(json.RawMessage(nil), sub.Metadata...)
		}
		if err := r.store.Save(ctx, Record{
			Board:    sub.Board.Name,
			Period:   sub.Period,
			Account:  sub.Account,
			Score:    newScore,
			Subscore: sub.Subscore,
			Metadata: meta,
			Achieved: time.Unix(0, e.achieved).UTC(),
		}); err != nil {
			return RankResult{}, err
		}
	}
	mb.periods[sub.Period] = idx
	idx.set(e)
	v := newView(idx, mb.hidden, filter)
	pub, _ := v.get(sub.Account)
	return RankResult{Entry: pub, Total: v.total(), Improved: true}, nil
}

// Top returns up to limit entries from 1-based rank offset+1 onward.
func (r *MemoryRanker) Top(ctx context.Context, board Board, period string, offset, limit int, filter RankFilter) ([]Entry, int, error) {
	if err := ctx.Err(); err != nil {
		return nil, 0, err
	}
	mb := r.peekBoard(board.Name)
	if mb == nil {
		return []Entry{}, 0, nil
	}
	mb.mu.RLock()
	defer mb.mu.RUnlock()
	v := newView(mb.periods[period], mb.hidden, filter)
	total := v.total()
	if offset < 0 || limit <= 0 || offset >= total {
		return []Entry{}, total, nil
	}
	return v.window(offset+1, limit), total, nil
}

// Around returns account's entry with up to radius entries on each side.
func (r *MemoryRanker) Around(ctx context.Context, board Board, period, account string, radius int, filter RankFilter) ([]Entry, int, error) {
	if err := ctx.Err(); err != nil {
		return nil, 0, err
	}
	mb := r.peekBoard(board.Name)
	if mb == nil {
		return nil, 0, ErrNotRanked
	}
	mb.mu.RLock()
	defer mb.mu.RUnlock()
	v := newView(mb.periods[period], mb.hidden, filter)
	e, ok := v.get(account)
	if !ok {
		return nil, 0, ErrNotRanked
	}
	n := v.total()
	first := max(1, min(e.Rank-radius, n-2*radius))
	return v.window(first, 2*radius+1), n, nil
}

// Rank returns account's entry at its 1-based rank in the period.
func (r *MemoryRanker) Rank(ctx context.Context, board Board, period, account string, filter RankFilter) (Entry, error) {
	if err := ctx.Err(); err != nil {
		return Entry{}, err
	}
	mb := r.peekBoard(board.Name)
	if mb == nil {
		return Entry{}, ErrNotRanked
	}
	mb.mu.RLock()
	defer mb.mu.RUnlock()
	v := newView(mb.periods[period], mb.hidden, filter)
	e, ok := v.get(account)
	if !ok {
		return Entry{}, ErrNotRanked
	}
	return e, nil
}

// Friends returns the visible entries of accounts in rank order.
func (r *MemoryRanker) Friends(ctx context.Context, board Board, period string, accounts []string, filter RankFilter) ([]Entry, int, error) {
	if err := ctx.Err(); err != nil {
		return nil, 0, err
	}
	mb := r.peekBoard(board.Name)
	if mb == nil {
		return []Entry{}, 0, nil
	}
	mb.mu.RLock()
	defer mb.mu.RUnlock()
	v := newView(mb.periods[period], mb.hidden, filter)
	entries := make([]Entry, 0, len(accounts))
	seen := make(map[string]bool, len(accounts))
	for _, a := range accounts {
		if seen[a] {
			continue
		}
		seen[a] = true
		if e, ok := v.get(a); ok {
			entries = append(entries, e)
		}
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Rank < entries[j].Rank })
	return entries, v.total(), nil
}

// Total returns the number of visible entries in the period.
func (r *MemoryRanker) Total(ctx context.Context, board Board, period string, filter RankFilter) (int, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	mb := r.peekBoard(board.Name)
	if mb == nil {
		return 0, nil
	}
	mb.mu.RLock()
	defer mb.mu.RUnlock()
	return newView(mb.periods[period], mb.hidden, filter).total(), nil
}

// DropPeriod removes every entry of board in period and returns how many were removed.
func (r *MemoryRanker) DropPeriod(ctx context.Context, board, period string) (int, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	mb := r.peekBoard(board)
	if mb == nil {
		if r.store != nil {
			if err := r.store.Drop(ctx, board, period); err != nil {
				return 0, err
			}
		}
		return 0, nil
	}
	mb.mu.Lock()
	defer mb.mu.Unlock()
	if r.store != nil {
		if err := r.store.Drop(ctx, board, period); err != nil {
			return 0, err
		}
	}
	var removed int
	if idx := mb.periods[period]; idx != nil {
		removed = idx.n
		delete(mb.periods, period)
	}
	return removed, nil
}

// SaveHidden records a hiding of h.Account on h.Board, persisting it to the backing store when present.
func (r *MemoryRanker) SaveHidden(ctx context.Context, h Hidden) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	mb := r.board(h.Board)
	mb.mu.Lock()
	defer mb.mu.Unlock()
	if r.store != nil {
		if err := r.store.SaveHidden(ctx, h); err != nil {
			return err
		}
	}
	mb.hidden[h.Account] = h
	return nil
}

// DeleteHidden removes the hiding of account on board, persisting the change when a backing store is present.
func (r *MemoryRanker) DeleteHidden(ctx context.Context, board, account string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	mb := r.board(board)
	mb.mu.Lock()
	defer mb.mu.Unlock()
	if r.store != nil {
		if err := r.store.DeleteHidden(ctx, board, account); err != nil {
			return err
		}
	}
	delete(mb.hidden, account)
	return nil
}

// deleteAccount removes account from period (or every period of board when period is empty)
// and returns the removed records (unsorted).
func (r *MemoryRanker) deleteAccount(ctx context.Context, board, period, account string) ([]Record, error) {
	mb := r.board(board)
	mb.mu.Lock()
	defer mb.mu.Unlock()
	var removed []Record
	if period == "" {
		for id, idx := range mb.periods {
			if e, ok := idx.get(account); ok {
				removed = append(removed, e.record(board, id))
			}
		}
		if r.store != nil {
			if err := r.store.DeleteAccount(ctx, board, "", account); err != nil {
				return nil, err
			}
		}
		for _, rec := range removed {
			mb.periods[rec.Period].delete(account)
		}
		return removed, nil
	}
	idx := mb.periods[period]
	if idx == nil {
		return nil, ErrNotRanked
	}
	e, ok := idx.get(account)
	if !ok {
		return nil, ErrNotRanked
	}
	if r.store != nil {
		if err := r.store.DeleteAccount(ctx, board, period, account); err != nil {
			return nil, err
		}
	}
	idx.delete(account)
	return []Record{e.record(board, period)}, nil
}

// getHidden returns the stored hiding for account on board.
func (r *MemoryRanker) getHidden(board, account string) (Hidden, bool) {
	mb := r.peekBoard(board)
	if mb == nil {
		return Hidden{}, false
	}
	mb.mu.RLock()
	defer mb.mu.RUnlock()
	h, ok := mb.hidden[account]
	return h, ok
}

// activeHidden returns the active hidings on board at now, sorted by account.
func (r *MemoryRanker) activeHidden(board string, now time.Time) []Hidden {
	mb := r.peekBoard(board)
	if mb == nil {
		return []Hidden{}
	}
	mb.mu.RLock()
	defer mb.mu.RUnlock()
	out := make([]Hidden, 0, len(mb.hidden))
	for _, h := range mb.hidden {
		if h.Active(now) {
			out = append(out, h)
		}
	}
	sortHidden(out)
	return out
}

// periodsOf returns the sorted period IDs currently held in memory for board.
func (r *MemoryRanker) periodsOf(board string) []string {
	mb := r.peekBoard(board)
	if mb == nil {
		return nil
	}
	mb.mu.RLock()
	defer mb.mu.RUnlock()
	return sortedKeys(mb.periods)
}

// entryAll returns account's entry at its rank among all entries (hidden or not),
// the total entry count, and whether account is actively hidden at now, all under one lock.
func (r *MemoryRanker) entryAll(board, period, account string, now time.Time) (Entry, int, bool, error) {
	mb := r.peekBoard(board)
	if mb == nil {
		return Entry{}, 0, false, ErrNotRanked
	}
	mb.mu.RLock()
	defer mb.mu.RUnlock()
	v := newView(mb.periods[period], mb.hidden, RankFilter{IncludeHidden: true, Now: now})
	e, ok := v.get(account)
	if !ok {
		return Entry{}, 0, false, ErrNotRanked
	}
	h, hidden := mb.hidden[account]
	return e, v.total(), hidden && h.Active(now), nil
}

// dropFromMemory deletes period from memory even if the store drop fails (preserving Service.rotate semantics).
func (r *MemoryRanker) dropFromMemory(board, period string) int {
	mb := r.peekBoard(board)
	if mb == nil {
		return 0
	}
	mb.mu.Lock()
	defer mb.mu.Unlock()
	if idx := mb.periods[period]; idx != nil {
		n := idx.n
		delete(mb.periods, period)
		return n
	}
	return 0
}

// cloneMeta returns a defensive copy of metadata, or nil when empty.
func cloneMeta(m json.RawMessage) json.RawMessage {
	if len(m) == 0 {
		return nil
	}
	return slices.Clone(m)
}
