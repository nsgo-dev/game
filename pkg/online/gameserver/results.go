package gameserver

import (
	"bytes"
	"context"
	"errors"
	"slices"
	"sync"
)

// ErrResultConflict is returned by ResultsBackend.Commit for a different result for a match already committed, or a record grant whose version is stale.
var ErrResultConflict = errors.New("gameserver: match result conflict")

// ErrResultInvalid reports a result with an empty match ID, record key, wallet account or currency, or score board or account, a record key granted twice, or a nil score sink.
var ErrResultInvalid = errors.New("gameserver: invalid match result")

// ResultCommit is an idempotent match outcome with server-owned grants and scores.
type ResultCommit struct {
	MatchID string
	Records []RecordGrant
	Wallet  []WalletGrant
	Scores  []ScoreGrant
}

// RecordGrant replaces the record at Key with Value. Version is the version the caller read, 0 for a record that does not exist yet; it must equal the stored record's version, else the commit is a conflict. A commit stores the record at Version+1.
type RecordGrant struct {
	Key     string
	Version uint64
	Value   []byte
}

// WalletGrant changes Account's balance of Currency by Amount.
type WalletGrant struct {
	Account, Currency string
	Amount            int64
}

// ScoreGrant records Score for Account on Board, keeping the account's best score.
type ScoreGrant struct {
	Board, Account string
	Score          int64
}

// ResultReceipt identifies a committed result. Applied is false for an identical retry of a result already committed.
type ResultReceipt struct {
	MatchID string
	Applied bool
}

// ScoreSink receives scores from the result outbox. Deliver may be retried after a transient failure and must be idempotent for a score grant.
type ScoreSink interface {
	Deliver(context.Context, ScoreGrant) error
}

// ResultsBackend is an in-memory store of committed match results, the records, balances and best scores they grant, and an outbox of score grants waiting for delivery. It is safe for concurrent use.
type ResultsBackend struct {
	mu        sync.Mutex
	committed map[string]ResultCommit
	records   map[string]RecordGrant
	wallet    map[string]int64
	scores    map[string]int64
	outbox    []ScoreGrant
}

// NewResultsBackend returns an empty backend.
func NewResultsBackend() *ResultsBackend {
	return &ResultsBackend{committed: map[string]ResultCommit{}, records: map[string]RecordGrant{}, wallet: map[string]int64{}, scores: map[string]int64{}}
}

// Commit applies r's grants once per match ID and queues its score grants in the outbox. Retrying a committed match with the same grants returns a receipt with Applied false; a different result for the same match, or a record grant whose version does not match the stored record, is ErrResultConflict and applies nothing. An invalid result is ErrResultInvalid and applies nothing.
func (b *ResultsBackend) Commit(ctx context.Context, r ResultCommit) (ResultReceipt, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return ResultReceipt{}, err
	}
	if b == nil || r.MatchID == "" {
		return ResultReceipt{}, ErrResultInvalid
	}
	r = cloneResult(r)
	if err := validateResult(r); err != nil {
		return ResultReceipt{}, err
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if old, ok := b.committed[r.MatchID]; ok {
		if equalResult(old, r) {
			return ResultReceipt{MatchID: r.MatchID}, nil
		}
		return ResultReceipt{}, ErrResultConflict
	}
	for _, g := range r.Records {
		if b.records[g.Key].Version != g.Version {
			return ResultReceipt{}, ErrResultConflict
		}
	}
	for _, g := range r.Records {
		b.records[g.Key] = RecordGrant{Key: g.Key, Version: g.Version + 1, Value: bytes.Clone(g.Value)}
	}
	for _, g := range r.Wallet {
		b.wallet[g.Account+":"+g.Currency] += g.Amount
	}
	for _, g := range r.Scores {
		key := g.Board + ":" + g.Account
		if best, ok := b.scores[key]; !ok || g.Score > best {
			b.scores[key] = g.Score
		}
		b.outbox = append(b.outbox, g)
	}
	b.committed[r.MatchID] = r
	return ResultReceipt{MatchID: r.MatchID, Applied: true}, nil
}

// validateResult refuses empty keys and a record key granted twice, before Commit takes the lock or changes anything.
func validateResult(r ResultCommit) error {
	seen := make(map[string]struct{}, len(r.Records))
	for _, g := range r.Records {
		if g.Key == "" {
			return ErrResultInvalid
		}
		if _, ok := seen[g.Key]; ok {
			return ErrResultInvalid
		}
		seen[g.Key] = struct{}{}
	}
	for _, g := range r.Wallet {
		if g.Account == "" || g.Currency == "" {
			return ErrResultInvalid
		}
	}
	for _, g := range r.Scores {
		if g.Board == "" || g.Account == "" {
			return ErrResultInvalid
		}
	}
	return nil
}

// equalResult reports whether b repeats a grant for grant, so a retry with a different payload is a conflict rather than a no-op.
func equalResult(a, b ResultCommit) bool {
	return a.MatchID == b.MatchID &&
		slices.EqualFunc(a.Records, b.Records, func(x, y RecordGrant) bool {
			return x.Key == y.Key && x.Version == y.Version && bytes.Equal(x.Value, y.Value)
		}) &&
		slices.Equal(a.Wallet, b.Wallet) &&
		slices.Equal(a.Scores, b.Scores)
}

// cloneResult copies r so a caller reusing its slices cannot change the committed result that later retries are compared with.
func cloneResult(r ResultCommit) ResultCommit {
	r.Records = slices.Clone(r.Records)
	for i := range r.Records {
		r.Records[i].Value = bytes.Clone(r.Records[i].Value)
	}
	r.Wallet = slices.Clone(r.Wallet)
	r.Scores = slices.Clone(r.Scores)
	return r
}

// Has reports whether a result for matchID has been committed.
func (b *ResultsBackend) Has(matchID string) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	_, ok := b.committed[matchID]
	return ok
}

// Record returns the stored record for key, if one has been committed. Its Version is the stored version, the one the next grant for key must name.
func (b *ResultsBackend) Record(key string) (RecordGrant, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	g, ok := b.records[key]
	g.Value = bytes.Clone(g.Value)
	return g, ok
}

// Balance returns the accumulated wallet amount for account and currency.
func (b *ResultsBackend) Balance(account, currency string) int64 {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.wallet[account+":"+currency]
}

// BestScore returns the highest score committed for board and account.
func (b *ResultsBackend) BestScore(board, account string) (int64, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	score, ok := b.scores[board+":"+account]
	return score, ok
}

// PendingScores returns a copy of score grants waiting for delivery.
func (b *ResultsBackend) PendingScores() []ScoreGrant {
	b.mu.Lock()
	defer b.mu.Unlock()
	return slices.Clone(b.outbox)
}

// DeliverScores drains the score outbox in order. A failed delivery leaves the failed grant and all following grants queued for a later retry.
func (b *ResultsBackend) DeliverScores(ctx context.Context, sink ScoreSink) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if sink == nil {
		return ErrResultInvalid
	}
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		b.mu.Lock()
		if len(b.outbox) == 0 {
			b.mu.Unlock()
			return nil
		}
		grant := b.outbox[0]
		b.mu.Unlock()
		if err := sink.Deliver(ctx, grant); err != nil {
			return err
		}
		b.mu.Lock()
		if len(b.outbox) > 0 && b.outbox[0] == grant {
			b.outbox = b.outbox[1:]
		}
		b.mu.Unlock()
	}
}
