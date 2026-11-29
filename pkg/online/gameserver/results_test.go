package gameserver

import (
	"context"
	"errors"
	"testing"
)

type scoreSink struct {
	fail bool
	got  []ScoreGrant
}

func (s *scoreSink) Deliver(_ context.Context, g ScoreGrant) error {
	if s.fail {
		return errors.New("temporary outage")
	}
	s.got = append(s.got, g)
	return nil
}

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
	if got := b.Balance("a", "coin"); got != 12 {
		t.Fatalf("balance = %d, want 12", got)
	}
	if got, ok := b.BestScore("b", "a"); !ok || got != 10 {
		t.Fatalf("score=(%d,%v)", got, ok)
	}
	if record, ok := b.Record("xp:a"); !ok || record.Version != 2 || string(record.Value) != "2" {
		t.Fatalf("record = %+v %v, want version 2 value 2", record, ok)
	}
}

func TestResultsRetryComparesPayloadAndCopiesRecordBytes(t *testing.T) {
	b := NewResultsBackend()
	value := []byte("won")
	r := ResultCommit{MatchID: "m", Records: []RecordGrant{{Key: "k", Version: 0, Value: value}}}
	if _, err := b.Commit(context.Background(), r); err != nil {
		t.Fatal(err)
	}
	value[0] = 'x'
	if _, err := b.Commit(context.Background(), r); !errors.Is(err, ErrResultConflict) {
		t.Fatalf("mutated retry error=%v, want conflict", err)
	}
	record, ok := b.Record("k")
	if !ok || string(record.Value) != "won" || record.Version != 1 {
		t.Fatalf("record=%+v, want original value at version 1", record)
	}
	record.Value[0] = 'y'
	if again, _ := b.Record("k"); string(again.Value) != "won" {
		t.Fatalf("Record returned the stored bytes: %q", again.Value)
	}
}

func TestResultsOutboxRetriesAfterDeliveryFailure(t *testing.T) {
	b := NewResultsBackend()
	result := ResultCommit{MatchID: "m", Scores: []ScoreGrant{{Board: "ranked", Account: "a", Score: 7}}}
	if _, err := b.Commit(context.Background(), result); err != nil {
		t.Fatal(err)
	}
	sink := &scoreSink{fail: true}
	if err := b.DeliverScores(context.Background(), sink); err == nil {
		t.Fatal("outage was ignored")
	}
	if len(b.PendingScores()) != 1 {
		t.Fatalf("pending after outage = %d, want 1", len(b.PendingScores()))
	}
	sink.fail = false
	if err := b.DeliverScores(context.Background(), sink); err != nil {
		t.Fatal(err)
	}
	if len(sink.got) != 1 || len(b.PendingScores()) != 0 {
		t.Fatalf("delivered=%v pending=%v", sink.got, b.PendingScores())
	}
	if err := b.DeliverScores(context.Background(), nil); !errors.Is(err, ErrResultInvalid) {
		t.Fatalf("nil sink = %v, want ErrResultInvalid", err)
	}
}

func TestResultsRejectsInvalidGrantBeforeMutation(t *testing.T) {
	wallet := []WalletGrant{{Account: "a", Currency: "coin", Amount: 5}}
	for name, r := range map[string]ResultCommit{
		"empty match":      {Wallet: wallet},
		"empty record key": {MatchID: "m", Records: []RecordGrant{{Key: ""}}, Wallet: wallet},
		"duplicate key":    {MatchID: "m", Records: []RecordGrant{{Key: "k"}, {Key: "k"}}, Wallet: wallet},
		"empty account":    {MatchID: "m", Wallet: []WalletGrant{{Currency: "coin", Amount: 5}}},
		"empty currency":   {MatchID: "m", Wallet: []WalletGrant{{Account: "a", Amount: 5}}},
		"empty board":      {MatchID: "m", Wallet: wallet, Scores: []ScoreGrant{{Account: "a", Score: 1}}},
		"empty score user": {MatchID: "m", Wallet: wallet, Scores: []ScoreGrant{{Board: "b", Score: 1}}},
	} {
		b := NewResultsBackend()
		var ctx context.Context // Commit treats a nil context as context.Background.
		if _, err := b.Commit(ctx, r); !errors.Is(err, ErrResultInvalid) {
			t.Fatalf("%s: err=%v, want ErrResultInvalid", name, err)
		}
		if got := b.Balance("a", "coin"); got != 0 || b.Has("m") || len(b.PendingScores()) != 0 {
			t.Fatalf("%s: invalid result mutated backend: balance=%d committed=%v", name, got, b.Has("m"))
		}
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
