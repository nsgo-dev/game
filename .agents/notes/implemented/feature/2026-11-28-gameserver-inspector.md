# Agent Note: Keep live inspection on the admin handler

Status: implemented

## Problem

Operators needed runtime, per-match and profiling evidence without exposing pprof or process details on the player-facing listener (#1699). Two parallel changes answered this with two handlers: `gameserver.Inspector` (runtime view and named pprof profiles) and a standalone `pkg/online/inspect` (match, room and peer views, runtime view, opt-in `net/http/pprof` routes) for servers that do not use `gameserver`. They used different status codes (401 and 403), different pprof paths and a different runtime view, so an operator tool had to know which one a server mounted.

## Decision

`gameserver.Inspector` is the one inspection handler; `pkg/online/inspect` is removed. It is an explicit HTTP handler with an authorization callback: a nil callback, or one that returns false, refuses every route with 401, and it answers only `GET`. Each request reads its view afresh, so an operator sees the current state, not the state at startup.

- `/admin/v1/runtime` always serves the JSON runtime view.
- `Inspector.Provider` (an `InspectProvider` with `Matches`, `Rooms` and `Peers`) adds `/admin/v1/matches`, `/admin/v1/rooms` and `/admin/v1/peers`, JSON lists of `InspectMatch`, `InspectRoom` and `InspectPeer`. The provider is application code over its own state, so the handler is not coupled to `Runner` or `Rooms`; a server that does not run its matches on `gameserver` still mounts it.
- `Inspector.Pprof` adds `/admin/v1/pprof/<name>` for any `runtime/pprof` profile and `/admin/v1/pprof/profile?seconds=N` for a CPU profile. It is off by default: a handler mounted for its JSON views, for example behind a dashboard's credentials, serves no profiles.

The JSON keys are an operator-facing contract: add keys, never rename them. Runtime: `goroutines`, `heapBytes`, `heapInUse`, `numGC`, `gcPauseTotalNs`. Match: `name`, `rate`, `ticks`, `overruns`. Room: `id`, `state`, `members`, `created`. Peer: `id`, `room`, `inbox`.

Profiles default to the gzipped protobuf `go tool pprof` reads, served as `application/octet-stream`; `?debug=N` with N > 0 gives the text form, matching `net/http/pprof` so existing operator habits carry over. The CPU profile is recorded into a buffer and written only when it completes, `seconds` defaults to 30 and is capped at 300 because only one CPU profile can run in the process at a time, and a second request while one runs gets 409.

## Alternatives considered

- Keep `pkg/online/inspect` and drop `gameserver.Inspector`. Its config struct and provider interface were the better shape for match, room and peer views, and those are merged here; but it imported `net/http/pprof`, whose `init` registers every profiling route on `http.DefaultServeMux`, so any server that also served the default mux exposed pprof without authorization. It also served the process command line, which can carry secrets.
- Keep both, documenting one as the standalone form. Rejected: two contracts for the same operator view drift (they already differed in status codes and runtime keys).
- Register pprof globally on `http.DefaultServeMux`: rejected because it can accidentally expose profiling on a player-facing server.
- Serve profiles as text only: rejected because `go tool pprof` cannot read the text form of most profiles, which is the main reason to fetch one.
- Make authorization a bearer-token policy inside the package: rejected because deployments use different admin identity systems.
- Allow every request when the callback is nil: rejected because a forgotten callback would expose profiling and server state to anyone who reaches the listener.
- Serve pprof by default: rejected because profiling costs CPU and reveals code structure, so an operator turns it on deliberately.

## Consequences

The handler is safe to omit from public listeners and easy to compose with an authenticated admin mux. Views are snapshots and do not hold server locks; a provider that does is the application's bug. A server that mounted the handler for profiles must now set `Pprof`. The `/debug/pprof/` index and `cmdline` routes of the removed package are gone. Still open under #1699: the `Inspect` state dump of one match, per-match tick timings recorded by `Runner`, and the `game server inspect` subcommand, which wait on the admin listener (#1328) and the match mailbox (#1695).

Tests in `pkg/online/gameserver/inspector_test.go` cover authorization on every route, method refusal, the runtime keys, provider views that change between requests and their JSON shapes, pprof absence by default, named and CPU profiles, and path traversal.
