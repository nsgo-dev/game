package sqlitestore_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/nsgo-dev/game/pkg/online/leaderboard/selfhost"
	"github.com/nsgo-dev/game/pkg/online/leaderboard/selfhost/sqlitestore"
)

func TestConcurrentBestScore(t *testing.T) {
	ctx := context.Background()
	s, err := sqlitestore.Open(ctx, ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	s.Configure([]selfhost.Board{{Name: "scores", Order: selfhost.Descending}})
	var wg sync.WaitGroup
	for i := int64(1); i <= 32; i++ {
		wg.Add(1)
		go func(score int64) {
			defer wg.Done()
			if err := s.Save(ctx, selfhost.Record{Board: "scores", Period: "all", Account: "ada", Score: score, Achieved: time.Unix(score, 0)}); err != nil {
				t.Errorf("save: %v", err)
			}
		}(i)
	}
	wg.Wait()
	records, err := s.Records(ctx, "scores", "all")
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 1 || records[0].Score != 32 {
		t.Fatalf("records=%+v", records)
	}
}

func TestBestScoreKeepsTieAndRejectsWorseRetry(t *testing.T) {
	s, err := sqlitestore.Open(context.Background(), ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	s.Configure([]selfhost.Board{{Name: "scores", Order: selfhost.Descending}})
	first := selfhost.Record{Board: "scores", Period: "all", Account: "ada", Score: 10, Achieved: time.Unix(20, 0)}
	if err := s.Save(context.Background(), first); err != nil {
		t.Fatal(err)
	}
	if err := s.Save(context.Background(), selfhost.Record{Board: "scores", Period: "all", Account: "ada", Score: 10, Achieved: time.Unix(10, 0)}); err != nil {
		t.Fatal(err)
	}
	if err := s.Save(context.Background(), selfhost.Record{Board: "scores", Period: "all", Account: "ada", Score: 9, Achieved: time.Unix(1, 0)}); err != nil {
		t.Fatal(err)
	}
	rows, err := s.Records(context.Background(), "scores", "all")
	if err != nil || len(rows) != 1 || !rows[0].Achieved.Equal(first.Achieved) {
		t.Fatalf("rows=%+v err=%v", rows, err)
	}
}

func TestSubscoreMetadataAndOperatorsPersist(t *testing.T) {
	ctx := context.Background()
	s, err := sqlitestore.Open(ctx, ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	s.Configure([]selfhost.Board{{Name: "best", Order: selfhost.Descending}, {Name: "rating", Order: selfhost.Descending, Operator: selfhost.OperatorSet, Validation: selfhost.SignedByServer}})
	save := func(r selfhost.Record) {
		t.Helper()
		if err := s.Save(ctx, r); err != nil {
			t.Fatal(err)
		}
	}
	save(selfhost.Record{Board: "best", Period: "all", Account: "ada", Score: 10, Subscore: 1, Metadata: json.RawMessage(`{"car":"red"}`), Achieved: time.Unix(1, 0)})
	save(selfhost.Record{Board: "best", Period: "all", Account: "ada", Score: 10, Subscore: 3, Metadata: json.RawMessage(`{"car":"blue"}`), Achieved: time.Unix(2, 0)})
	save(selfhost.Record{Board: "best", Period: "all", Account: "ada", Score: 10, Subscore: 2, Achieved: time.Unix(3, 0)})
	rows, err := s.Records(ctx, "best", "all")
	if err != nil || len(rows) != 1 || rows[0].Subscore != 3 || string(rows[0].Metadata) != `{"car":"blue"}` {
		t.Fatalf("best rows=%+v err=%v, want subscore 3 with its metadata", rows, err)
	}
	save(selfhost.Record{Board: "rating", Period: "all", Account: "ada", Score: 1500, Achieved: time.Unix(1, 0)})
	save(selfhost.Record{Board: "rating", Period: "all", Account: "ada", Score: 1400, Achieved: time.Unix(2, 0)})
	rows, err = s.Records(ctx, "rating", "all")
	if err != nil || len(rows) != 1 || rows[0].Score != 1400 || rows[0].Metadata != nil {
		t.Fatalf("set rows=%+v err=%v, want the lower score the service set", rows, err)
	}
}

func TestOpenMigratesVersion1Schema(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "lb.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	for _, st := range []string{
		`CREATE TABLE leaderboard_schema (version INTEGER NOT NULL)`,
		`INSERT INTO leaderboard_schema(version) VALUES (1)`,
		`CREATE TABLE leaderboard_records (board TEXT NOT NULL, period TEXT NOT NULL, account TEXT NOT NULL, score BIGINT NOT NULL, achieved BIGINT NOT NULL, PRIMARY KEY(board,period,account))`,
		`INSERT INTO leaderboard_records VALUES ('scores','all','ada',7,5)`,
	} {
		if _, err := db.ExecContext(ctx, st); err != nil {
			t.Fatal(err)
		}
	}
	db.Close()
	s, err := sqlitestore.Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	rows, err := s.Records(ctx, "scores", "all")
	if err != nil || len(rows) != 1 || rows[0].Score != 7 || rows[0].Subscore != 0 || rows[0].Metadata != nil {
		t.Fatalf("rows=%+v err=%v", rows, err)
	}
	var v int
	if err := s.DB().QueryRowContext(ctx, `SELECT version FROM leaderboard_schema`).Scan(&v); err != nil || v != 2 {
		t.Fatalf("schema version = %d, %v; want 2", v, err)
	}
}
