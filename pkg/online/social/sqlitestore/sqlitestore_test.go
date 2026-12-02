//go:build !js && !wasip1

package sqlitestore_test

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/nsgo-dev/game/pkg/online/social"
	"github.com/nsgo-dev/game/pkg/online/social/sqlitestore"
	"github.com/nsgo-dev/game/pkg/online/social/storetest"
)

func TestMemorySQLiteContract(t *testing.T) {
	storetest.Run(t, func(t *testing.T) social.Store {
		t.Helper()
		s, err := sqlitestore.Open(context.Background(), ":memory:")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = s.Close() })
		return s
	})
}

func TestFileSQLiteContractAndPersistence(t *testing.T) {
	storetest.Run(t, func(t *testing.T) social.Store {
		t.Helper()
		p := filepath.Join(t.TempDir(), "social.db")
		s, err := sqlitestore.Open(context.Background(), p)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = s.Close() })
		return s
	})

	ctx := context.Background()
	p := filepath.Join(t.TempDir(), "persist.db")
	now := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)

	s1, err := sqlitestore.Open(ctx, p)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s1.AddFriend(ctx, "ana", "ben", social.AddLimits{MaxFriends: 100}, now); err != nil {
		t.Fatal(err)
	}
	if _, err := s1.AddFriend(ctx, "ben", "ana", social.AddLimits{MaxFriends: 100}, now); err != nil {
		t.Fatal(err)
	}
	if _, err := s1.SetFriendCode(ctx, "ana", "ABCD-2345", now); err != nil {
		t.Fatal(err)
	}
	if err := s1.Close(); err != nil {
		t.Fatal(err)
	}

	s2, err := sqlitestore.Open(ctx, p)
	if err != nil {
		t.Fatal(err)
	}
	defer s2.Close()

	page, err := s2.Friends(ctx, "ana", social.StateFriend, "", 10)
	if err != nil || len(page.Edges) != 1 || page.Edges[0].Other != "ben" {
		t.Fatalf("persisted friends = (%+v, %v)", page, err)
	}
	code, err := s2.FriendCode(ctx, "ana")
	if err != nil || code != "ABCD-2345" {
		t.Fatalf("persisted code = (%q, %v)", code, err)
	}
}

func TestNewerSchemaRefusedAndBadPaths(t *testing.T) {
	ctx := context.Background()
	for _, bad := range []string{"", "foo?bar", "foo#bar"} {
		if s, err := sqlitestore.Open(ctx, bad); err == nil {
			_ = s.Close()
			t.Fatalf("Open(%q) succeeded, want error", bad)
		}
	}

	p := filepath.Join(t.TempDir(), "future.db")
	s, err := sqlitestore.Open(ctx, p)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB().ExecContext(ctx, `UPDATE social_schema SET version = 99`); err != nil {
		t.Fatal(err)
	}
	_ = s.Close()

	if s2, err := sqlitestore.Open(ctx, p); err == nil {
		_ = s2.Close()
		t.Fatal("opened a database with a newer schema version")
	}
}
