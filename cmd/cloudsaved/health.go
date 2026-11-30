//go:build !js && !wasip1

package main

import (
	"context"
	"fmt"
	"io"
	"log/slog"

	"github.com/nsgo-dev/game/pkg/online/cloudsave/sqlstore"
	"github.com/nsgo-dev/game/pkg/online/servicehealth"
)

// newHealth returns serve's deployment endpoints: /readyz pings the database, and /metrics exports the player listener's requests and the store's live slots and stored bytes. The metrics listener serves it; a listener that carries other routes too mounts it with Register.
func newHealth(store *sqlstore.Store, requests *servicehealth.Requests, log *slog.Logger) *servicehealth.Health {
	h := servicehealth.New(store.DB().PingContext)
	h.AddCollector(requests.Collect)
	h.AddCollector(func(ctx context.Context, w io.Writer) {
		st, err := store.Stats(ctx)
		if err != nil {
			log.Warn("cloudsaved: metrics", "err", err)
			return
		}
		fmt.Fprintf(w, "# HELP nsgo_cloudsave_slots Slots whose newest version is a save, not a deletion.\n")
		fmt.Fprintf(w, "# TYPE nsgo_cloudsave_slots gauge\nnsgo_cloudsave_slots %d\n", st.Slots)
		fmt.Fprintf(w, "# HELP nsgo_cloudsave_stored_bytes Payload bytes of every kept version of every slot.\n")
		fmt.Fprintf(w, "# TYPE nsgo_cloudsave_stored_bytes gauge\nnsgo_cloudsave_stored_bytes %d\n", st.Bytes)
	})
	return h
}
