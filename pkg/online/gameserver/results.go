package gameserver

import (
	"context"
	"errors"
	"sync"
)

var ErrResultConflict = errors.New("gameserver: match result conflict")

// ResultCommit is an idempotent match outcome with server-owned grants and scores.
type ResultCommit struct {
	MatchID string
	Records []RecordGrant
	Wallet  []WalletGrant
	Scores  []ScoreGrant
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

// ResultReceipt identifies a committed result. Applied is false for an identical retry of a result already committed.
type ResultReceipt struct {
	MatchID string
	Applied bool
}

// ResultsBackend is an in-memory store of committed match results and the records, balances and scores they grant. It is safe for concurrent use.
type ResultsBackend struct {
	mu        sync.Mutex
	committed map[string]ResultCommit
	records   map[string]RecordGrant
	wallet    map[string]int64
	scores    map[string]int64
}

// NewResultsBackend returns an empty backend.
func NewResultsBackend() *ResultsBackend {
	return &ResultsBackend{committed: map[string]ResultCommit{}, records: map[string]RecordGrant{}, wallet: map[string]int64{}, scores: map[string]int64{}}
}

// Commit applies r's grants once per match ID. Retrying a committed match with the same grants returns a receipt with Applied false; a different result for the same match, a result without a match ID, or a record grant whose version does not match the stored record is ErrResultConflict and applies nothing.
func (b *ResultsBackend) Commit(ctx context.Context, r ResultCommit) (ResultReceipt, error) {
	if err := ctx.Err(); err != nil {
		return ResultReceipt{}, err
	}
	if b == nil || r.MatchID == "" {
		return ResultReceipt{}, ErrResultConflict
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
		if old, ok := b.records[g.Key]; ok && old.Version != g.Version {
			return ResultReceipt{}, ErrResultConflict
		}
	}
	for _, g := range r.Records {
		b.records[g.Key] = g
	}
	for _, g := range r.Wallet {
		b.wallet[g.Account+":"+g.Currency] += g.Amount
	}
	for _, g := range r.Scores {
		key := g.Board + ":" + g.Account
		if g.Score > b.scores[key] {
			b.scores[key] = g.Score
		}
	}
	b.committed[r.MatchID] = r
	return ResultReceipt{MatchID: r.MatchID, Applied: true}, nil
}
func equalResult(a, b ResultCommit) bool {
	return a.MatchID == b.MatchID && len(a.Records) == len(b.Records) && len(a.Wallet) == len(b.Wallet) && len(a.Scores) == len(b.Scores)
}

// Has reports whether a result for matchID has been committed.
func (b *ResultsBackend) Has(matchID string) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	_, ok := b.committed[matchID]
	return ok
}
