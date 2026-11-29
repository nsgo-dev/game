# Agent Note: Keep live inspection on the admin handler

Status: implemented

## Problem

Operators needed runtime and profiling evidence without exposing pprof or process details on the player-facing listener (#1699).

## Decision

`gameserver.Inspector` is an explicit HTTP handler with an authorization callback. It serves a point-in-time JSON runtime view and named pprof profiles only after authorization. Applications mount it only on their admin listener.

The runtime view's JSON keys (`goroutines`, `heapBytes`, `heapInUse`, `numGC`, `gcPauseTotalNs`) are an operator-facing contract: add keys, never rename them. Profiles default to the gzipped protobuf `go tool pprof` reads, served as `application/octet-stream`; `?debug=N` with N > 0 gives the text form, matching `net/http/pprof` so existing operator habits carry over.

## Alternatives considered

- Register pprof globally on `http.DefaultServeMux`: rejected because it can accidentally expose profiling on a player-facing server.
- Serve profiles as text only: rejected because `go tool pprof` cannot read the text form of most profiles, which is the main reason to fetch one.
- Make authorization a bearer-token policy inside the package: rejected because deployments use different admin identity systems.

## Consequences

The handler is safe to omit from public listeners and easy to compose with an authenticated admin mux. Runtime values are snapshots and do not hold server locks. This is a first slice of #1699: the match, room and peer views, the `Inspect` state dump and the `game server inspect` subcommand wait on the admin listener (#1328) and the match mailbox (#1695).
