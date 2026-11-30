package gameserver

import (
	"bytes"
	"context"
	"errors"
	"sync"
)

// ErrResultConflict reports a retry that differs from the result already committed for its match, or a record grant whose version does not match the stored record.
var ErrResultConflict = errors.New("gameserver: match result conflict")

// ErrResultInvalid reports a result with an empty match ID, record key, wallet account or currency, or score board or account, a record key granted twice, or a nil score sink.
var ErrResultInvalid = errors.New("gameserver: invalid match result")

// ResultCommit is an idempotent match outcome with server-owned grants and scores.
type ResultCommit struct {
	MatchID string
	// Epoch and DataVersion identify the room epoch and pinned data tables
	// that produced this result. Zero leaves either value unspecified.
	Epoch       uint64
	DataVersion uint64
	Records     []RecordGrant
	Wallet      []WalletGrant
	Scores      []ScoreGrant
}

// RecordGrant replaces the record at Key with Value. Version must equal the stored record's version, else the commit is a conflict.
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

// ResultReceipt identifies a committed result and repeats its match metadata.
// Applied is false for an identical retry of a result already committed.
type ResultReceipt struct {
	MatchID     string
	Epoch       uint64
	DataVersion uint64
	Applied     bool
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

// Commit applies r's grants once per match ID and queues its score grants in the outbox. An identical retry returns a receipt with Applied false. A different result for the same match, or a record grant whose version does not match the stored record, is ErrResultConflict and applies nothing. An invalid result is ErrResultInvalid and applies nothing.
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
	receipt := ResultReceipt{MatchID: r.MatchID, Epoch: r.Epoch, DataVersion: r.DataVersion}
	if old, ok := b.committed[r.MatchID]; ok {
		if equalResult(old, r) {
			return receipt, nil
		}
		return ResultReceipt{}, ErrResultConflict
	}
	for _, g := range r.Records {
		if old, ok := b.records[g.Key]; (!ok && g.Version != 0) || (ok && old.Version != g.Version) {
			return ResultReceipt{}, ErrResultConflict
		}
	}
	for _, g := range r.Records {
		g.Version++
		g.Value = bytes.Clone(g.Value)
		b.records[g.Key] = g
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
	receipt.Applied = true
	return receipt, nil
}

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
func equalResult(a, b ResultCommit) bool {
	if a.MatchID != b.MatchID || a.Epoch != b.Epoch || a.DataVersion != b.DataVersion ||
		len(a.Records) != len(b.Records) || len(a.Wallet) != len(b.Wallet) || len(a.Scores) != len(b.Scores) {
		return false
	}
	for i := range a.Records {
		if a.Records[i].Key != b.Records[i].Key || a.Records[i].Version != b.Records[i].Version || !bytes.Equal(a.Records[i].Value, b.Records[i].Value) {
			return false
		}
	}
	for i := range a.Wallet {
		if a.Wallet[i] != b.Wallet[i] {
			return false
		}
	}
	for i := range a.Scores {
		if a.Scores[i] != b.Scores[i] {
			return false
		}
	}
	return true
}

func cloneResult(r ResultCommit) ResultCommit {
	r.Records = append([]RecordGrant(nil), r.Records...)
	for i := range r.Records {
		r.Records[i].Value = append([]byte(nil), r.Records[i].Value...)
	}
	r.Wallet = append([]WalletGrant(nil), r.Wallet...)
	r.Scores = append([]ScoreGrant(nil), r.Scores...)
	return r
}

// Has reports whether a result for matchID has been committed.
func (b *ResultsBackend) Has(matchID string) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	_, ok := b.committed[matchID]
	return ok
}

// Record returns the current grant for key, if one has been committed.
func (b *ResultsBackend) Record(key string) (RecordGrant, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	g, ok := b.records[key]
	g.Value = append([]byte(nil), g.Value...)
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
	return append([]ScoreGrant(nil), b.outbox...)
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
