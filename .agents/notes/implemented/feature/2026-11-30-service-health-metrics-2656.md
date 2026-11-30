# Agent Note: Health, readiness and metrics on the account, cloud save and leaderboard daemons

Status: implemented

## Problem

`gameserver.Health` served `/healthz`, `/readyz` and Prometheus `/metrics` for the game server, but `accountsd`, `cloudsaved` and `leaderboardd` mounted only the player handler. A load balancer had no readiness probe that follows the database, and an operator had no request, sign-in or storage series to graph (#2656). The admin listener of #2652 is being built at the same time and will want to carry the same endpoints.

## Decision

A new package, `pkg/online/servicehealth`, holds what every service shares:

- `Serve(w, r, ready, metrics)` answers one request for `/healthz`, `/readyz` or `/metrics`, with the method and path handling `gameserver.Health` had. `gameserver.Health.ServeHTTP` now calls it, and its label escaping and float formatting moved to `servicehealth.Label` and `FormatFloat`; its series, collectors and API are unchanged.
- `Health` holds a readiness check `func(ctx) error` (run under a 2 s timeout, so a hung database reads as not ready) and a list of `Collector`s, which take the scrape's context because the daemons' collectors query the database. `Register(mux)` mounts the three endpoints on any `ServeMux`, which is the hook #2652's admin listener calls; `Listen` serves them on a listener of their own with short timeouts.
- `Requests` wraps the player handler and records `nsgo_http_requests_total{route,code}` and the `nsgo_http_request_duration_seconds{route}` histogram. The route label is `Request.Pattern`, which the inner `ServeMux` sets on the same request pointer the wrapper holds, so the label set is bounded by the route table; unmatched requests and CORS preflights answered before routing count as `route="unmatched"`.
- `AuditCollector` exports any `Dropped() uint64`, such as `*audit.Writer`, as `nsgo_audit_dropped_total`. No daemon writes an audit log yet, so none wires it; #2652 adds the writer and the collector with it.

Each daemon config (`accounts.Config`, `cloudsave.Config`, `selfhost.Config`) gains an optional `metrics` listen address, validated by `servicehealth.CheckAddr`, written last and only when set, so existing version 1 files read and write unchanged and the version stays 1. With it set, `serve` opens a second listener and logs its address; without it no endpoint exists anywhere. The services themselves ignore the field.

Readiness is `sql.DB.PingContext` on the store's database; `leaderboardd -data` checks that the score directory still exists. The daemon-specific series come from the stores at scrape time: `accounts/sqlstore.Store.Stats` and `cloudsave/sqlstore.Store.Stats` count rows with one query each, and `leaderboardd` reads `Page.Total` of each board's current period from the in-memory index. Sign-ins and their failures are the 2xx and 4xx/5xx counts of the four sign-in routes in `Requests`, so they need no hook in `accounts`.

## Alternatives considered

- **Reuse `gameserver.Health` directly in the daemons**: no new package. Rejected because its built-in series are peers, rooms and match ticks, which mean nothing for an HTTP service, and the daemons would import the netcode packages `gameserver` depends on.
- **A Prometheus client library**: histograms and escaping for free. Rejected for the reason the game server's metrics note gives (one endpoint, hand-written text already), see [server metrics](2026-11-28-server-metrics.md).
- **Counting sign-ins with a hook in `accounts.Service`**: exact per-method results. Rejected for now because the HTTP status already tells a sign-in's outcome, and a hook would widen the `accounts` API for one consumer; a game that builds its own server can still count in its own handler.
- **Caching the store counts between scrapes**: protects a huge database from a COUNT per scrape. Not done: the queries are a primary-key or index count, the docs ask for a 15 s or longer scrape interval on a large database, and a cache would make the series lag behind the database for no measured gain.
- **Waiting for #2652's admin listener**: one listener per daemon. Rejected because the issue wants the endpoints when the admin listener is off too; `Register` lets the admin listener carry them later without changing this code.

## Consequences

- **Benefits**: every daemon answers readiness probes that follow its database and exports request, sign-in and storage series; the game server and the daemons answer probes the same way; the admin listener can mount the endpoints with one call.
- **Costs and known limits**: `Requests` takes a mutex per request. A panicking handler is not recorded. The route label relies on the inner `ServeMux` receiving the same `*http.Request` the wrapper passed, which holds for the CORS wrapper and the services' handlers; a wrapper that clones the request would turn every route into `unmatched`. The sign-in route list in `cmd/accountsd/health.go` must follow `accounts.Service.Handler`'s patterns; the daemon test covers the guest and email routes. `nsgo_audit_dropped_total` appears only once #2652 gives the daemons an audit writer.
- **Verification**: `go tool nsgo test` on `pkg/online/servicehealth` (probes, a fake SQL driver whose ping fails and recovers for the 503-then-200 readiness contract, request counting through a pass-through wrapper, histogram buckets), `pkg/online/gameserver` (unchanged output under the strict exposition parser), the store `Stats` tests on SQLite and, in the Postgres CI job, Postgres, and the daemon tests that start `serve` with and without `metrics`, scrape the series and check the player listener never answers the probes.
