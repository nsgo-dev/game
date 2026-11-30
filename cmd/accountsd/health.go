//go:build !js && !wasip1

package main

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"

	"github.com/nsgo-dev/game/pkg/online/accounts/sqlstore"
	"github.com/nsgo-dev/game/pkg/online/servicehealth"
)

// signInRoutes are the routes of accounts.Service.Handler that sign a device in, with the method label each one's sign-ins carry.
var signInRoutes = []struct{ route, method string }{
	{"POST /v1/guest", "guest"},
	{"POST /v1/register", "register"},
	{"POST /v1/signin/email", "email"},
	{"POST /v1/signin/identity", "identity"},
}

// newHealth returns serve's deployment endpoints: /readyz pings the database, and /metrics exports the player listener's requests, the sign-ins among them and the store's accounts and sessions. The metrics listener serves it; a listener that carries other routes too mounts it with Register.
func newHealth(store *sqlstore.Store, requests *servicehealth.Requests, log *slog.Logger) *servicehealth.Health {
	h := servicehealth.New(store.DB().PingContext)
	h.AddCollector(requests.Collect)
	h.AddCollector(func(_ context.Context, w io.Writer) { writeSignIns(w, requests) })
	h.AddCollector(func(ctx context.Context, w io.Writer) {
		st, err := store.Stats(ctx)
		if err != nil {
			log.Warn("accountsd: metrics", "err", err)
			return
		}
		fmt.Fprintf(w, "# HELP nsgo_accounts_accounts Accounts in the store.\n")
		fmt.Fprintf(w, "# TYPE nsgo_accounts_accounts gauge\nnsgo_accounts_accounts %d\n", st.Accounts)
		fmt.Fprintf(w, "# HELP nsgo_accounts_sessions Open device sessions: signed in and not yet signed out.\n")
		fmt.Fprintf(w, "# TYPE nsgo_accounts_sessions gauge\nnsgo_accounts_sessions %d\n", st.Sessions)
	})
	return h
}

// writeSignIns writes nsgo_accounts_signins_total, the sign-ins that returned credentials, and nsgo_accounts_signin_failures_total, the ones answered with an error status, each labeled method.
func writeSignIns(w io.Writer, requests *servicehealth.Requests) {
	ok := make([]uint64, len(signInRoutes))
	failed := make([]uint64, len(signInRoutes))
	for i, r := range signInRoutes {
		for code, n := range requests.Codes(r.route) {
			switch {
			case code >= http.StatusOK && code < http.StatusMultipleChoices:
				ok[i] += n
			case code >= http.StatusBadRequest:
				failed[i] += n
			}
		}
	}
	fmt.Fprintf(w, "# HELP nsgo_accounts_signins_total Sign-ins that returned credentials, by method.\n")
	fmt.Fprintf(w, "# TYPE nsgo_accounts_signins_total counter\n")
	for i, r := range signInRoutes {
		fmt.Fprintf(w, "nsgo_accounts_signins_total{%s} %d\n", servicehealth.Label("method", r.method), ok[i])
	}
	fmt.Fprintf(w, "# HELP nsgo_accounts_signin_failures_total Sign-ins refused or failed, by method.\n")
	fmt.Fprintf(w, "# TYPE nsgo_accounts_signin_failures_total counter\n")
	for i, r := range signInRoutes {
		fmt.Fprintf(w, "nsgo_accounts_signin_failures_total{%s} %d\n", servicehealth.Label("method", r.method), failed[i])
	}
}
