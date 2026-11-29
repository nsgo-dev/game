// Package sqlstore persists self-hosted leaderboard records in SQLite or Postgres.
package sqlstore

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/nsgo-dev/game/pkg/online/leaderboard/selfhost"
)

// SchemaVersion is the version of the leaderboard schema New migrates a database to. Version 2 adds each record's subscore and metadata.
const SchemaVersion = 2

// Dialect is what differs between the SQL databases a Store supports: the name, the column type of blobs, whether placeholders are numbered ($1) rather than ?, and the statements, if any, that lock the migration and one record in a transaction.
type Dialect struct {
	Name, Blob              string
	Numbered                bool
	MigrateLock, LockRecord string
}

// SQLite is the dialect of SQLite databases.
var SQLite = Dialect{Name: "sqlite", Blob: "BLOB"}

// Postgres is the dialect of Postgres databases.
var Postgres = Dialect{Name: "postgres", Blob: "BIGINT", Numbered: true, MigrateLock: `SELECT pg_advisory_xact_lock(16801680)`, LockRecord: `SELECT pg_advisory_xact_lock(16801680, hashtext(?))`}

// Store is a selfhost.Store in an SQL database: one row per board, period and account, with the account's score, subscore and metadata.
type Store struct {
	db     *sql.DB
	d      Dialect
	boards map[string]selfhost.Board
}

var _ selfhost.Store = (*Store)(nil)

// New migrates db's leaderboard schema to SchemaVersion under dialect d and returns a store over it. A schema newer than SchemaVersion is refused.
func New(ctx context.Context, db *sql.DB, d Dialect) (*Store, error) {
	if db == nil || d.Name == "" || d.Blob == "" {
		return nil, errors.New("leaderboard sqlstore: need database and dialect")
	}
	s := &Store{db: db, d: d, boards: map[string]selfhost.Board{}}
	if err := s.migrate(ctx); err != nil {
		return nil, err
	}
	return s, nil
}

// DB returns the store's database.
func (s *Store) DB() *sql.DB { return s.db }

// Close closes the store's database.
func (s *Store) Close() error { return s.db.Close() }

// Configure tells the store each board's order and operator. On a best board Save keeps the better score, the lowest of an ascending board and the highest of any other, with a higher subscore breaking a tie; on a set, increment or decrement board Save stores the record the service computed.
func (s *Store) Configure(boards []selfhost.Board) {
	for _, b := range boards {
		s.boards[b.Name] = b
	}
}
func (s *Store) q(q string) string {
	if !s.d.Numbered {
		return q
	}
	n := 0
	out := make([]byte, 0, len(q))
	for i := 0; i < len(q); i++ {
		if q[i] == '?' {
			n++
			out = append(out, '$')
			out = append(out, fmt.Sprint(n)...)
		} else {
			out = append(out, q[i])
		}
	}
	return string(out)
}
func (s *Store) migrate(ctx context.Context) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("leaderboard sqlstore: migrate: %w", err)
	}
	defer tx.Rollback()
	if s.d.MigrateLock != "" {
		if _, err = tx.ExecContext(ctx, s.d.MigrateLock); err != nil {
			return fmt.Errorf("leaderboard sqlstore: migrate: %w", err)
		}
	}
	if _, err = tx.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS leaderboard_schema (version INTEGER NOT NULL)`); err != nil {
		return fmt.Errorf("leaderboard sqlstore: migrate: %w", err)
	}
	var v int
	err = tx.QueryRowContext(ctx, `SELECT version FROM leaderboard_schema`).Scan(&v)
	fresh := errors.Is(err, sql.ErrNoRows)
	if err != nil && !fresh {
		return fmt.Errorf("leaderboard sqlstore: migrate: %w", err)
	}
	if v > SchemaVersion {
		return fmt.Errorf("leaderboard sqlstore: schema version %d is newer than %d", v, SchemaVersion)
	}
	var stmts []string
	if fresh {
		stmts = []string{`CREATE TABLE IF NOT EXISTS leaderboard_records (board TEXT NOT NULL, period TEXT NOT NULL, account TEXT NOT NULL, score BIGINT NOT NULL, achieved BIGINT NOT NULL, subscore BIGINT NOT NULL DEFAULT 0, metadata TEXT NOT NULL DEFAULT '', PRIMARY KEY(board,period,account))`, `CREATE INDEX IF NOT EXISTS leaderboard_order ON leaderboard_records(board,period,score,achieved,account)`, s.q(`INSERT INTO leaderboard_schema(version) VALUES (?)`)}
	} else if v < 2 {
		// Version 1 rows have no subscore or metadata; they read as zero and none.
		stmts = []string{`ALTER TABLE leaderboard_records ADD COLUMN subscore BIGINT NOT NULL DEFAULT 0`, `ALTER TABLE leaderboard_records ADD COLUMN metadata TEXT NOT NULL DEFAULT ''`, s.q(`UPDATE leaderboard_schema SET version=?`)}
	}
	for i, st := range stmts {
		if i == len(stmts)-1 {
			_, err = tx.ExecContext(ctx, st, SchemaVersion)
		} else {
			_, err = tx.ExecContext(ctx, st)
		}
		if err != nil {
			return fmt.Errorf("leaderboard sqlstore: migrate: %w", err)
		}
	}
	return tx.Commit()
}

// Load calls fn with every stored record, ordered by board, period and account, stopping at fn's first error.
func (s *Store) Load(ctx context.Context, fn func(selfhost.Record) error) error {
	rows, err := s.db.QueryContext(ctx, `SELECT board,period,account,score,achieved,subscore,metadata FROM leaderboard_records ORDER BY board,period,account`)
	if err != nil {
		return fmt.Errorf("leaderboard sqlstore: load: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var b, p, a, meta string
		var score, ns, sub int64
		if err := rows.Scan(&b, &p, &a, &score, &ns, &sub, &meta); err != nil {
			return fmt.Errorf("leaderboard sqlstore: load: %w", err)
		}
		rec := selfhost.Record{Board: b, Period: p, Account: a, Score: score, Subscore: sub, Achieved: time.Unix(0, ns).UTC()}
		if meta != "" {
			rec.Metadata = json.RawMessage(meta)
		}
		if err := fn(rec); err != nil {
			return err
		}
	}
	return rows.Err()
}

// Save stores rec. On a best board it leaves the stored record when the account already has a better score in that period, or an equal score with an equal or higher subscore, so concurrent writers keep the best; on any other board it replaces the record.
func (s *Store) Save(ctx context.Context, rec selfhost.Record) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("leaderboard sqlstore: save: %w", err)
	}
	defer tx.Rollback()
	if s.d.LockRecord != "" {
		key := rec.Board + "/" + rec.Period + "/" + rec.Account
		if _, err = tx.ExecContext(ctx, s.q(s.d.LockRecord), key); err != nil {
			return fmt.Errorf("leaderboard sqlstore: save: %w", err)
		}
	}
	var oldScore, oldSub int64
	err = tx.QueryRowContext(ctx, s.q(`SELECT score,subscore FROM leaderboard_records WHERE board=? AND period=? AND account=?`), rec.Board, rec.Period, rec.Account).Scan(&oldScore, &oldSub)
	if err == nil {
		if !s.replaces(rec, oldScore, oldSub) {
			return tx.Commit()
		}
		_, err = tx.ExecContext(ctx, s.q(`UPDATE leaderboard_records SET score=?,achieved=?,subscore=?,metadata=? WHERE board=? AND period=? AND account=?`), rec.Score, rec.Achieved.UnixNano(), rec.Subscore, string(rec.Metadata), rec.Board, rec.Period, rec.Account)
	} else if errors.Is(err, sql.ErrNoRows) {
		_, err = tx.ExecContext(ctx, s.q(`INSERT INTO leaderboard_records(board,period,account,score,achieved,subscore,metadata) VALUES (?,?,?,?,?,?,?)`), rec.Board, rec.Period, rec.Account, rec.Score, rec.Achieved.UnixNano(), rec.Subscore, string(rec.Metadata))
	}
	if err != nil {
		return fmt.Errorf("leaderboard sqlstore: save: %w", err)
	}
	return tx.Commit()
}

// replaces reports whether rec should replace a stored record with oldScore and oldSub.
func (s *Store) replaces(rec selfhost.Record, oldScore, oldSub int64) bool {
	b := s.boards[rec.Board]
	if b.Operator != "" && b.Operator != selfhost.OperatorBest {
		return true
	}
	if rec.Score != oldScore {
		if b.Order == selfhost.Ascending {
			return rec.Score < oldScore
		}
		return rec.Score > oldScore
	}
	return rec.Subscore > oldSub
}

// Drop deletes every record of board in period.
func (s *Store) Drop(ctx context.Context, board, period string) error {
	_, err := s.db.ExecContext(ctx, s.q(`DELETE FROM leaderboard_records WHERE board=? AND period=?`), board, period)
	if err != nil {
		return fmt.Errorf("leaderboard sqlstore: drop: %w", err)
	}
	return nil
}

// Records returns records in deterministic order and is intended for diagnostics and tests.
func (s *Store) Records(ctx context.Context, board, period string) ([]selfhost.Record, error) {
	var out []selfhost.Record
	err := s.Load(ctx, func(r selfhost.Record) error {
		if r.Board == board && r.Period == period {
			out = append(out, r)
		}
		return nil
	})
	sort.Slice(out, func(i, j int) bool { return out[i].Account < out[j].Account })
	return out, err
}
