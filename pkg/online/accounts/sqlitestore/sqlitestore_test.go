//go:build !js && !wasip1

package sqlitestore_test

import (
	"context"
	"database/sql"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/nsgo-dev/game/pkg/online/accounts"
	"github.com/nsgo-dev/game/pkg/online/accounts/sqlitestore"
	"github.com/nsgo-dev/game/pkg/online/accounts/sqlstore"
	"github.com/nsgo-dev/game/pkg/online/accounts/storetest"
)

func TestContractInMemory(t *testing.T) {
	storetest.Run(t, func(t *testing.T) accounts.Store {
		s, err := sqlitestore.Open(t.Context(), ":memory:")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = s.Close() })
		return s
	})
}

func TestContractInFile(t *testing.T) {
	storetest.Run(t, func(t *testing.T) accounts.Store {
		s, err := sqlitestore.Open(t.Context(), filepath.Join(t.TempDir(), "accounts.db"))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = s.Close() })
		return s
	})
}

func TestReopenKeepsAccounts(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "accounts.db")
	s, err := sqlitestore.Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	created := time.Date(2026, 11, 23, 9, 0, 0, 0, time.UTC)
	if err := s.CreateAccount(ctx, accounts.Account{ID: "a1", Email: "ada@example.com", Created: created}, "hash", accounts.Identity{Provider: "steam", Subject: "765"}); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	s, err = sqlitestore.Open(ctx, path)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	defer s.Close()
	a, err := s.AccountByIdentity(ctx, accounts.Identity{Provider: "steam", Subject: "765"})
	if err != nil || a.ID != "a1" || a.Email != "ada@example.com" || !a.Created.Equal(created) {
		t.Fatalf("after reopen: %+v, %v", a, err)
	}
}

func TestNewerSchemaIsRefused(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "accounts.db")
	s, err := sqlitestore.Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB().ExecContext(ctx, `UPDATE accounts_schema SET version = 99`); err != nil {
		t.Fatal(err)
	}
	_ = s.Close()
	if s, err := sqlitestore.Open(ctx, path); err == nil {
		_ = s.Close()
		t.Fatal("opened a database with a newer schema")
	}
}

func TestOpenRefusesBadPaths(t *testing.T) {
	for _, p := range []string{"", "a.db?mode=ro", "a.db#x"} {
		if _, err := sqlitestore.Open(context.Background(), p); err == nil {
			t.Errorf("Open(%q) succeeded", p)
		}
	}
}

// checkStats creates two accounts and three sessions, ends one and checks Stats after each step.
func checkStats(t *testing.T, s *sqlstore.Store) {
	t.Helper()
	ctx := context.Background()
	want := func(accts, sessions int64) {
		t.Helper()
		st, err := s.Stats(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if st != (sqlstore.Stats{Accounts: accts, Sessions: sessions}) {
			t.Fatalf("Stats = %+v, want %d accounts and %d sessions", st, accts, sessions)
		}
	}
	want(0, 0)
	created := time.Date(2026, 11, 30, 9, 0, 0, 0, time.UTC)
	for _, id := range []string{"a1", "a2"} {
		if err := s.CreateAccount(ctx, accounts.Account{ID: id, Created: created}, ""); err != nil {
			t.Fatal(err)
		}
	}
	for i, acct := range []string{"a1", "a1", "a2"} {
		sess := accounts.Session{ID: fmt.Sprintf("s%d", i), AccountID: acct, SecretHash: "hash", Created: created}
		if err := s.CreateSession(ctx, sess); err != nil {
			t.Fatal(err)
		}
	}
	want(2, 3)
	if err := s.DeleteSession(ctx, "s1"); err != nil {
		t.Fatal(err)
	}
	want(2, 2)
}

func TestStatsCountAccountsAndSessions(t *testing.T) {
	s, err := sqlitestore.Open(t.Context(), ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	checkStats(t, s)
}

// version1Schema is the schema sqlstore wrote at version 1, before accounts had suspensions.
var version1Schema = []string{
	`CREATE TABLE accounts_schema (version INTEGER NOT NULL)`,
	`INSERT INTO accounts_schema (version) VALUES (1)`,
	`CREATE TABLE accounts (id TEXT PRIMARY KEY, email TEXT UNIQUE, password_hash TEXT NOT NULL DEFAULT '', created_at BIGINT NOT NULL)`,
	`CREATE TABLE account_identities (provider TEXT NOT NULL, subject TEXT NOT NULL, account_id TEXT NOT NULL REFERENCES accounts(id) ON DELETE CASCADE, created_at BIGINT NOT NULL, PRIMARY KEY (provider, subject), UNIQUE (account_id, provider))`,
	`CREATE TABLE account_sessions (id TEXT PRIMARY KEY, account_id TEXT NOT NULL REFERENCES accounts(id) ON DELETE CASCADE, secret_hash TEXT NOT NULL, created_at BIGINT NOT NULL)`,
	`CREATE INDEX account_sessions_account ON account_sessions (account_id)`,
	`INSERT INTO accounts (id, email, password_hash, created_at) VALUES ('a1', 'ada@example.com', 'hash', 1795000000000)`,
	`INSERT INTO account_sessions (id, account_id, secret_hash, created_at) VALUES ('s1', 'a1', 'secret', 1795000000000)`,
}

func TestOpenUpgradesVersion1Schema(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "accounts.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	for _, stmt := range version1Schema {
		if _, err := db.ExecContext(ctx, stmt); err != nil {
			t.Fatalf("%s: %v", stmt, err)
		}
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	s, err := sqlitestore.Open(ctx, path)
	if err != nil {
		t.Fatalf("open a version 1 database: %v", err)
	}
	// Close whichever store s is at the end, the reopened one included: Windows cannot remove a database file that is still open.
	defer func() { _ = s.Close() }()
	var version int
	if err := s.DB().QueryRowContext(ctx, `SELECT version FROM accounts_schema`).Scan(&version); err != nil || version != sqlstore.SchemaVersion {
		t.Fatalf("schema version after the upgrade = %d, %v; want %d", version, err, sqlstore.SchemaVersion)
	}
	a, err := s.Account(ctx, "a1")
	if err != nil || a.Email != "ada@example.com" || a.EmailVerified || a.Suspension != nil {
		t.Fatalf("upgraded account = %+v, %v", a, err)
	}
	if err := s.SetSuspension(ctx, "a1", &accounts.Suspension{Since: a.Created, Reason: "spam", Actor: "op:ada"}); err != nil {
		t.Fatal(err)
	}
	if sessions, err := s.Sessions(ctx, "a1"); err != nil || len(sessions) != 1 {
		t.Fatalf("upgraded sessions = %v, %v", sessions, err)
	}
	_ = s.Close()
	// Opening it again leaves the upgraded schema alone.
	s, err = sqlitestore.Open(ctx, path)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	if a, err := s.Account(ctx, "a1"); err != nil || a.Suspension == nil || a.Suspension.Reason != "spam" {
		t.Fatalf("after reopening: %+v, %v", a, err)
	}
}

// version2Schema is the schema sqlstore wrote at version 2, before email verification and codes existed.
var version2Schema = []string{
	`CREATE TABLE accounts_schema (version INTEGER NOT NULL)`,
	`INSERT INTO accounts_schema (version) VALUES (2)`,
	`CREATE TABLE accounts (id TEXT PRIMARY KEY, email TEXT UNIQUE, password_hash TEXT NOT NULL DEFAULT '', created_at BIGINT NOT NULL, suspended_at BIGINT, suspended_until BIGINT, suspension_reason TEXT NOT NULL DEFAULT '', suspended_by TEXT NOT NULL DEFAULT '')`,
	`CREATE TABLE account_identities (provider TEXT NOT NULL, subject TEXT NOT NULL, account_id TEXT NOT NULL REFERENCES accounts(id) ON DELETE CASCADE, created_at BIGINT NOT NULL, PRIMARY KEY (provider, subject), UNIQUE (account_id, provider))`,
	`CREATE TABLE account_sessions (id TEXT PRIMARY KEY, account_id TEXT NOT NULL REFERENCES accounts(id) ON DELETE CASCADE, secret_hash TEXT NOT NULL, created_at BIGINT NOT NULL)`,
	`CREATE INDEX account_sessions_account ON account_sessions (account_id)`,
	`INSERT INTO accounts (id, email, password_hash, created_at) VALUES ('a1', 'ada@example.com', 'hash', 1795000000000)`,
}

func TestOpenUpgradesVersion2Schema(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "accounts-v2.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	for _, stmt := range version2Schema {
		if _, err := db.ExecContext(ctx, stmt); err != nil {
			t.Fatalf("%s: %v", stmt, err)
		}
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	s, err := sqlitestore.Open(ctx, path)
	if err != nil {
		t.Fatalf("open a version 2 database: %v", err)
	}
	defer func() { _ = s.Close() }()
	var version int
	if err := s.DB().QueryRowContext(ctx, `SELECT version FROM accounts_schema`).Scan(&version); err != nil || version != sqlstore.SchemaVersion {
		t.Fatalf("schema version after upgrade = %d, %v; want %d", version, err, sqlstore.SchemaVersion)
	}
	a, err := s.Account(ctx, "a1")
	if err != nil || a.Email != "ada@example.com" || a.EmailVerified {
		t.Fatalf("upgraded account = %+v, %v", a, err)
	}
	code := accounts.Code{
		ID: "v1", AccountID: "a1", Kind: accounts.CodeVerifyEmail, Email: "ada@example.com",
		SecretHash: "h1", Created: a.Created, Expires: a.Created.Add(time.Hour),
	}
	if err := s.CreateCode(ctx, code); err != nil {
		t.Fatal(err)
	}
	if _, err := s.VerifyEmailCode(ctx, "v1", "h1", a.Created.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if a, err := s.Account(ctx, "a1"); err != nil || !a.EmailVerified {
		t.Fatalf("account after verify on upgraded db = %+v, %v", a, err)
	}
}
