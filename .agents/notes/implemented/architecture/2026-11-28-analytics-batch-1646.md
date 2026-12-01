# Agent Note: Durable analytics batch queue, session context and self-hosted collector

Status: implemented

## Problem

`liveops.Analytics` originally dispatched events one at a time on the caller's goroutine, `Event` lacked install/session/sequence/device context needed for retention and deduplication, consent revocation needed to purge buffered queues and rotate install identifiers, and games that avoid third-party SDKs had no self-hosted collector, event catalog or durable warehouse sink (#1646).

## Decision

Split the analytics pipeline into a client queue in `pkg/online/liveops`, a headless NSGo-free wire/collector package in `pkg/online/liveops/analytics`, a PostgreSQL JSONB sink in `pkg/online/liveops/analytics/pgstore`, and a standalone daemon in `cmd/analyticsd` (while `analytics.Service.Handler` also mounts cleanly inside `pkg/online/backend`). This extends [Consent-aware analytics purge](../feature/2026-11-28-liveops-consent-purge.md).

### Client queue and state file formats

- `liveops.Event` is a type alias for `analytics.Event`, carrying `name`, `properties`, `time`, and optional context fields (`install`, `session`, `seq`, `app_version`, `platform`, `locale`).
- `liveops.NewBatchProviderWithOptions` never performs disk or network I/O on `Send`/`Track`. `Send` validates the event (finite JSON scalars, size caps and forbidden PII/free-text keys), stamps context under a short mutex, and pushes onto a bounded channel (`QueueBuffer`).
- A single background worker goroutine drains the channel in bursts to a bounded JSON Lines file (`BatchOptions.Path`, one `Event` JSON object per line, `0600` permissions) and enforces `MaxAge` (default 7 days) and `MaxBytes` (default 1 MiB) by atomically compacting and dropping the oldest whole lines first.
- Beside the queue sits a strict versioned JSON state sidecar (`<queue>.state.json`, `BatchStateVersion = 1`) holding `version`, `install`, `seq`, `session` and `last_active` so `(install, seq)` remains strictly monotonic across restarts. If the sidecar is missing or corrupt while a queue file exists, startup recovers `install` and the highest `seq` from the queue lines.
- Uploads run in at most one in-flight goroutine so slow networks never stall disk persistence; failures leave the queue intact and schedule exponential backoff with symmetric jitter (`InitialBackoff`, `MaxBackoff`, `JitterFraction`). `OnBackground` (and `AttachLifecycle`) flushes asynchronously and records the background timestamp; `OnForeground` rotates `session` when background time reaches `SessionTimeout`.
- `Purge` discards buffered channel items, increments a purge generation counter to ignore any in-flight upload completion, cancels in-flight HTTP uploads, removes both the queue file and state sidecar, resets `seq` to 0 and rotates `install` immediately without writing a new state file until consent is re-granted.
- `liveops.NewBatchProvider(path, maxBytes, sink)` retains its original synchronous behavior with no background goroutine so legacy callers that never call `Close` do not leak goroutines.

### HTTP sink contract, catalog and collector sinks

- `POST /v1/events` accepts `Content-Encoding: gzip` (default in `analytics.NewHTTPSink` and `BatchOptions.Endpoint`) or plain JSON Lines batches capped at `MaxBatchBytes` uncompressed (protecting against gzip bombs with 413) and `MaxBatchEvents` lines. `Authorization: Bearer <token>` is optional unless `RequireAuth` is true; any provided header is strictly verified with `authtoken.Verifier` (401 on invalid, expired or wrong-audience tokens, never silently downgrading to anonymous). Response is `200 OK` JSON `{"accepted": N, "duplicates": M}` with `Cache-Control: no-store`.
- `POST /v1/properties` requires a valid account bearer token and accepts `{"properties": {...}}` (up to 64 KiB, strict JSON scalars, forbidden PII keys refused), returning the updated `AccountProfile` (`account`, `first_seen`, `last_seen`, `properties`).
- Event catalogs (`CatalogVersion = 1`) and collector configs (`ConfigVersion = 1`) are strict versioned YAML documents (`KnownFields(true)`, trailing-document refusal, deterministic encoding, `*loaderr.Error` reporting). Catalogs control `unknownEvents` (`accept` or `refuse`), global caps and per-event property types, required keys and `maxLength`.
- Collector persistence sits behind `analytics.Sink` (`WriteEvents`, `UpdateProfile`, `Profile`):
  - `FileSink` appends deduplicated `Record` lines (`v: 1`, UTC millisecond RFC 3339 timestamps, fixed key order) into daily UTC `<yyyy-mm-dd>.jsonl` files (mirroring `pkg/online/audit`), reloads dedup keys from existing daily files on open, optionally expires files older than `Retain` days, and atomically writes `profiles.json` (`ProfilesVersion = 1`).
  - `pgstore.Sink` links `github.com/jackc/pgx/v5` in its own subpackage so games and file-backed collectors never pull Postgres dependencies. Events live in one table (`analytics_events`) with `properties JSONB` and a partial unique index `ON (install_id, seq) WHERE install_id <> '' AND seq > 0` for `ON CONFLICT DO NOTHING` deduplication across replicas; per-account profiles live in `analytics_profiles` with atomic `LEAST(first_seen)`, `GREATEST(last_seen)` and `JSONB` `||` merges.
- Server code (match results, granted purchases) emits through `Service.Emit` using the same catalog and sink, and updates audience attributes with `Service.UpdateProperties`. `DeriveSessions` and `DeriveSessionEvents` compute `session_start` and `session_end` (`duration_ms`, `event_count`) directly from event `session` IDs.

## Alternatives considered

- **Put collector and Postgres sink directly in `pkg/online/liveops`**: rejected because `liveops` imports NSGo (`core`, `cloud`) and putting `pgx/v5` there would bloat client binaries and break headless servers (`TestHeadlessPackagesDoNotDependOnNSGo`).
- **Make `NewBatchProvider` spawn a background goroutine unconditionally**: rejected because existing callers of the 3-argument constructor do not call `Close()` and tests inspect the queue file synchronously right after `Send`; keeping `NewBatchProvider` synchronous while introducing `NewBatchProviderWithOptions` preserves compatibility and clean goroutine lifecycle.
- **Emit `session_end` from client exit hooks**: rejected because mobile OSes kill backgrounded apps without running exit callbacks, causing systematic under-counting; deriving `session_start` and `session_end` from `session` IDs is deterministic and resilient to abrupt kills.
- **Accept arbitrary nested JSON maps in analytics properties**: rejected because arbitrary nesting defeats warehouse column/size caps and makes accidental PII leaks harder to audit; limiting properties to finite JSON scalars plus a forbidden PII key list keeps events predictable and reviewable.

## Consequences

- **Benefits**: client `Track` calls never block on disk or network I/O and allocate at most once (zero in steady state for `BatchProvider.Send`); offline queues survive restarts and retry with backoff without duplicates; revoking consent purges disk/memory queues and rotates the install ID; games can self-host `analyticsd` or embed `Service.Handler` into `backend.Backend` using either daily JSON Lines files or PostgreSQL JSONB.
- **Costs**: `NewBatchProviderWithOptions` callers must call `Close()` on shutdown to flush the in-memory channel and stop the worker goroutine; `FileSink` keeps seen `(install, seq)` keys in memory for retained daily files, so high-volume deployments should use `pgstore` or configure `Retain`.
- **Verification**: `go tool nsgo check` on each modified/new package, `GOFLAGS=-race go tool nsgo test` on `./pkg/online/liveops`, `./pkg/online/liveops/analytics`, `./pkg/online/liveops/analytics/pgstore`, `./cmd/analyticsd` and `./internal/repocheck`, `bun run verify-notes`, and `go run ./tools/changelog check`.
