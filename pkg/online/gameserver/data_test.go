package gameserver_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"testing/synctest"
	"time"

	"github.com/nsgo-dev/game/pkg/datatable"
	"github.com/nsgo-dev/game/pkg/online/gameserver"
)

func TestRunnerPinsItsMatchTablesUntilTheMatchStops(t *testing.T) {
	type item struct {
		Damage int `table:"damage"`
	}
	tables := datatable.NewSet(nil)
	path := filepath.Join(t.TempDir(), "items.yaml")
	if err := datatable.RegisterTable[item](tables, "items", path); err != nil {
		t.Fatal(err)
	}
	load := func(t *testing.T, data string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := tables.Reload(); err != nil {
			t.Fatal(err)
		}
	}
	load(t, "version: 1\nrows: [{damage: 10}]\n")
	synctest.Test(t, func(t *testing.T) {
		ctx, stop := context.WithCancel(t.Context())
		defer stop()
		first := &gameserver.Match{}
		oldTicks := make(chan *datatable.Snapshot)
		first.Update = func(time.Duration) {
			select {
			case oldTicks <- first.Data:
			case <-ctx.Done():
			}
		}
		done := make(chan error, 1)
		go func() {
			done <- (&gameserver.Runner{Data: tables, Matches: []*gameserver.Match{first}}).Run(ctx)
		}()

		original := <-oldTicks
		load(t, "version: 1\nrows: [{damage: 20}]\n")
		nextCtx, stopNext := context.WithCancel(t.Context())
		defer stopNext()
		second := &gameserver.Match{}
		second.Update = func(time.Duration) { stopNext() }
		if err := (&gameserver.Runner{Data: tables, Matches: []*gameserver.Match{second}}).Run(nextCtx); err != nil {
			t.Fatal(err)
		}
		stillOriginal := <-oldTicks
		stop()
		if err := <-done; err != nil {
			t.Fatal(err)
		}

		if stillOriginal != original || original.Version() != 1 || datatable.Rows[item](original, "items")[0].Damage != 10 {
			t.Fatal("the running match did not retain its original data")
		}
		if second.Data.Version() != 2 || datatable.Rows[item](second.Data, "items")[0].Damage != 20 {
			t.Fatal("the new match did not see the published reload")
		}
	})
}
