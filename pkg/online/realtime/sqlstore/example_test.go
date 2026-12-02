package sqlstore_test

import (
	"context"
	"database/sql"

	"github.com/nsgo-dev/game/pkg/online/realtime/sqlstore"
)

// New wraps an open *sql.DB with either sqlstore.SQLite or sqlstore.Postgres.
func ExampleNew() {
	var db *sql.DB
	if db != nil {
		_, _ = sqlstore.New(context.Background(), db, sqlstore.Postgres)
	}
}
