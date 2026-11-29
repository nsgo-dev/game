package gameserver

import (
	"context"
	"errors"
	"testing"
)

func TestResultsCommitIsIdempotentAndAtomic(t *testing.T) {
	b := NewResultsBackend()
	r := ResultCommit{MatchID: "room:1", Records: []RecordGrant{{Key: "xp:a", Version: 0, Value: []byte("1")}}, Wallet: []WalletGrant{{Account: "a", Currency: "coin", Amount: 5}}, Scores: []ScoreGrant{{Board: "b", Account: "a", Score: 10}}}
	got, e := b.Commit(context.Background(), r)
	if e != nil || !got.Applied {
		t.Fatalf("commit=%+v %v", got, e)
	}
	got, e = b.Commit(context.Background(), r)
	if e != nil || got.Applied {
		t.Fatalf("retry=%+v %v", got, e)
	}
	if b.wallet["a:coin"] != 5 {
		t.Fatalf("wallet after retry = %d, want 5", b.wallet["a:coin"])
	}
	// A second match that read the record before the first commit holds a stale version and must apply nothing.
	stale := ResultCommit{MatchID: "room:2", Records: []RecordGrant{{Key: "xp:a", Version: 0, Value: []byte("2")}}, Wallet: []WalletGrant{{Account: "a", Currency: "coin", Amount: 7}}}
	if _, e = b.Commit(context.Background(), stale); !errors.Is(e, ErrResultConflict) {
		t.Fatalf("stale version = %v, want ErrResultConflict", e)
	}
	if b.wallet["a:coin"] != 5 || string(b.records["xp:a"].Value) != "1" || b.Has("room:2") {
		t.Fatalf("stale commit applied: wallet=%d record=%q", b.wallet["a:coin"], b.records["xp:a"].Value)
	}
	stale.Records[0].Version = 1
	if got, e = b.Commit(context.Background(), stale); e != nil || !got.Applied {
		t.Fatalf("current version = %+v %v", got, e)
	}
}

func TestResultsCommitRejectsDifferentPayloadForSameMatch(t *testing.T) {
	b := NewResultsBackend()
	r := ResultCommit{MatchID: "room:1", Wallet: []WalletGrant{{Account: "a", Currency: "coin", Amount: 5}}}
	if _, e := b.Commit(context.Background(), r); e != nil {
		t.Fatal(e)
	}
	// Reusing the caller's slice must not rewrite what was committed.
	r.Wallet[0].Amount = 500
	if _, e := b.Commit(context.Background(), r); !errors.Is(e, ErrResultConflict) {
		t.Fatalf("different amount = %v, want ErrResultConflict", e)
	}
	if b.wallet["a:coin"] != 5 {
		t.Fatalf("wallet = %d, want 5", b.wallet["a:coin"])
	}
}

func TestResultsCommitKeepsFirstNegativeScore(t *testing.T) {
	b := NewResultsBackend()
	if _, e := b.Commit(context.Background(), ResultCommit{MatchID: "m", Scores: []ScoreGrant{{Board: "golf", Account: "a", Score: -3}}}); e != nil {
		t.Fatal(e)
	}
	if got, ok := b.scores["golf:a"]; !ok || got != -3 {
		t.Fatalf("score = %d, %v; want -3", got, ok)
	}
}
