//go:build !js && !wasip1

package pgstore_test

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"net/url"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/game/pkg/online/leaderboard/selfhost"
	"github.com/nsgo-dev/game/pkg/online/leaderboard/selfhost/pgstore"
	"github.com/nsgo-dev/game/pkg/online/leaderboard/selfhost/sqlstore"
)

// dsnEnv names the environment variable holding a Postgres URL the tests may create and drop schemas in. Without it the Postgres tests skip.
const dsnEnv = "LEADERBOARD_POSTGRES_DSN"

// schemaDSN creates a schema in the test database, drops it when the test ends, and returns a DSN whose search_path is that schema.
func schemaDSN(t *testing.T) string {
	t.Helper()
	dsn := os.Getenv(dsnEnv)
	if dsn == "" {
		t.Skipf("set %s to a Postgres URL to run the Postgres store tests", dsnEnv)
	}
	ctx := context.Background()
	admin, err := pgstore.Open(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = admin.Close() })
	var b [6]byte
	_, _ = rand.Read(b[:])
	schema := "leaderboard_test_" + hex.EncodeToString(b[:])
	if _, err := admin.DB().ExecContext(ctx, `CREATE SCHEMA `+schema); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = admin.DB().ExecContext(context.Background(), `DROP SCHEMA `+schema+` CASCADE`) })
	u, err := url.Parse(dsn)
	if err != nil || !strings.HasPrefix(u.Scheme, "postgres") {
		t.Fatalf("%s must be a postgres:// URL", dsnEnv)
	}
	q := u.Query()
	q.Set("search_path", schema)
	u.RawQuery = q.Encode()
	return u.String()
}

func TestOperatorChangesSurviveARestart(t *testing.T) {
	dsn := schemaDSN(t)
	checkOperatorChanges(t, func() *sqlstore.Store {
		s, err := pgstore.Open(context.Background(), dsn)
		if err != nil {
			t.Fatal(err)
		}
		return s
	})
}

func TestDeleteAccountAndHiddenInPostgres(t *testing.T) {
	dsn := schemaDSN(t)
	ctx := context.Background()
	s, err := pgstore.Open(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	at := time.Date(2026, 11, 25, 0, 0, 0, 0, time.UTC)
	for _, p := range []string{"2026-11-16", "2026-11-23"} {
		for _, a := range []string{"ada", "bob"} {
			if err := s.Save(ctx, selfhost.Record{Board: "weekly", Period: p, Account: a, Score: 1, Achieved: at}); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := s.DeleteAccount(ctx, "weekly", "2026-11-23", "ada"); err != nil {
		t.Fatal(err)
	}
	if rows, err := s.Records(ctx, "weekly", "2026-11-16"); err != nil || len(rows) != 2 {
		t.Fatalf("another period lost a record: %+v, %v", rows, err)
	}
	if err := s.DeleteAccount(ctx, "weekly", "", "bob"); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"2026-11-16", "2026-11-23"} {
		rows, err := s.Records(ctx, "weekly", p)
		var names []string
		for _, r := range rows {
			names = append(names, r.Account)
		}
		want := []string{"ada"}
		if p == "2026-11-23" {
			want = nil
		}
		if err != nil || !slices.Equal(names, want) {
			t.Fatalf("%s after deleting = %v, %v; want %v", p, names, err, want)
		}
	}
	h := selfhost.Hidden{Board: "weekly", Account: "ada", Reason: "first", At: at}
	if err := s.SaveHidden(ctx, h); err != nil {
		t.Fatal(err)
	}
	h.Reason, h.Until = "second", at.Add(time.Hour)
	if err := s.SaveHidden(ctx, h); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := s.SaveReset(ctx, selfhost.BoardReset{Board: "weekly", At: at}); err != nil {
			t.Fatal(err)
		}
	}
	st, err := s.LoadAdmin(ctx)
	if err != nil || len(st.Hidden) != 1 || st.Hidden[0].Reason != "second" || !st.Hidden[0].Until.Equal(h.Until) || len(st.Resets) != 1 {
		t.Fatalf("admin state = %+v, %v", st, err)
	}
	if err := s.DeleteHidden(ctx, "weekly", "ada"); err != nil {
		t.Fatal(err)
	}
	if st, err := s.LoadAdmin(ctx); err != nil || len(st.Hidden) != 0 {
		t.Fatalf("admin state after unhiding = %+v, %v", st, err)
	}
}

// checkOperatorChanges deletes, hides and resets through one service on a store from open, closes the store, and checks that a service on a store open returns again finds every change. sqlitestore's tests run the same steps.
func checkOperatorChanges(t *testing.T, open func() *sqlstore.Store) {
	t.Helper()
	ctx := context.Background()
	cfg, err := selfhost.ParseConfig([]byte("version: 1\nboards:\n  - name: high-score\n    order: descending\n    reset: allTime\n  - name: weekly\n    order: descending\n    reset: weekly\n"))
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 11, 25, 15, 30, 0, 0, time.UTC)
	clock := func() time.Time { return now }
	newService := func(s *sqlstore.Store) *selfhost.Service {
		svc, err := selfhost.New(ctx, cfg, selfhost.Options{Store: s, Now: clock})
		if err != nil {
			t.Fatal(err)
		}
		return svc
	}
	first := open()
	svc := newService(first)
	for _, sub := range []selfhost.Submission{{Board: "high-score", Account: "ada", Score: 30}, {Board: "high-score", Account: "bob", Score: 20}, {Board: "high-score", Account: "cy", Score: 10}, {Board: "weekly", Account: "ada", Score: 5}} {
		if _, err := svc.Submit(ctx, sub); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := svc.DeleteAccount(ctx, "high-score", selfhost.AllPeriods, "bob"); err != nil {
		t.Fatal(err)
	}
	until := now.Add(48 * time.Hour)
	if _, err := svc.Hide(ctx, selfhost.Hidden{Board: "high-score", Account: "cy", Until: until, Reason: "review", By: "op:ada"}); err != nil {
		t.Fatal(err)
	}
	now = now.Add(time.Hour)
	res, err := svc.ResetBoard(ctx, "weekly")
	if err != nil {
		t.Fatal(err)
	}
	cur := res.Current
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}

	second := open()
	defer second.Close()
	svc = newService(second)
	names := func(p selfhost.Page, err error) []string {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, e := range p.Entries {
			out = append(out, e.Account)
		}
		return out
	}
	if got := names(svc.Top(ctx, "high-score", "", 0, 10)); !slices.Equal(got, []string{"ada"}) {
		t.Fatalf("top after a restart = %v, want bob deleted and cy hidden", got)
	}
	if got := names(svc.TopAs(ctx, "cy", "high-score", "", 0, 10)); !slices.Equal(got, []string{"ada", "cy"}) {
		t.Fatalf("cy's top after a restart = %v", got)
	}
	if got := svc.Boards(ctx)[1].Current; got.ID != cur.ID || !got.Start.Equal(cur.Start) || !got.End.Equal(cur.End) {
		t.Fatalf("weekly period after a restart = %+v, want %+v", got, cur)
	}
	if got := names(svc.Top(ctx, "weekly", "previous", 0, 10)); !slices.Equal(got, []string{"ada"}) {
		t.Fatalf("the period the reset ended = %v", got)
	}
	hidden, err := svc.HiddenAccounts(ctx, "high-score")
	if err != nil || len(hidden) != 1 || !hidden[0].Until.Equal(until) || hidden[0].Reason != "review" || hidden[0].By != "op:ada" {
		t.Fatalf("hidden after a restart = %+v, %v", hidden, err)
	}
}
