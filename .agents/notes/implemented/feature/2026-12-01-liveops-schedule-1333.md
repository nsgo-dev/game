# Agent Note: wall-clock liveops schedules and leaderboard reset boundaries

Status: implemented

## Problem

Live games need wall-clock recurring resets (such as daily 04:00 JST quests or weekly Monday rotations) and limited-time event windows `[start, end)` evaluated from authoritative server time. Previously, `pkg/flow` timers only ran on the pausable game clock, `pkg/online/liveops` imported NSGo `core` (blocking headless servers and daemons from reusing it), and `pkg/online/leaderboard/selfhost` hardcoded UTC midnight period arithmetic privately with fixed 24-hour and 7-day durations that could not handle configurable reset hours, IANA time zones, or DST transitions.

## Decision

Add a standalone, NSGo-free package `pkg/online/liveops/schedule` that parses versioned `schedule.yaml` files, evaluates wall-clock periods and active event windows against a caller-supplied `time.Time`, embeds Go's `time/tzdata`, and drives `pkg/online/leaderboard/selfhost`'s resetting board periods:

- **Package isolation**: `pkg/online/liveops/schedule` imports only the Go standard library (including `_ "time/tzdata"` on every platform except Android, where `tzdata_embed.go`'s build constraint leaves it out because Go reads the system tzdata there), `go.yaml.in/yaml/v3`, and `pkg/loaderr`. It is registered in `internal/repocheck/headless_deps_test.go` so CI prevents NSGo imports from creeping in.
- **`schedule.yaml` format (`version: 1`)**:
  - Strict decoding (`KnownFields(true)`, duplicate-key refusal, single YAML document, `*loaderr.Error` with line/column/field/fix) and deterministic 2-space YAML `Marshal` that preserves omitted optional fields (`on`, `at`, `tz`) so load/save round-trips byte for byte.
  - `resets`: unique `name`, `every` (`day`, `week`, or `month`), optional lowercase weekday `on` (only for `week`, defaulting to `monday`), optional 24-hour `"HH:MM"` `at` (defaulting to `"00:00"`), and optional IANA `tz` (defaulting to `"UTC"`). `"Local"` is explicitly refused so schedules never depend on the host machine's timezone.
  - `events`: unique `id`, RFC 3339 `start` and `end` timestamps requiring an explicit timezone offset (`Z` or `±HH:MM`) with `end` strictly after `start`. `Active(now)` checks the half-open interval `[Start, End)` and preserves declaration order.
- **Calendar-based DST-safe period boundaries**: Period start and end instants are computed by shifting a UTC calendar date (`AddDate(0, 0, ±1)`, `±7`, or `AddDate(0, ±1, 0)`) and projecting `(y, m, d, hour, minute)` into the reset's `*time.Location`, rather than adding fixed `24h` or `168h` durations. Period IDs are formatted from the canonical local calendar anchor date (`YYYY-MM-DD` for `day`/`week`, `YYYY-MM` for `month`). Stepping until `Start <= now < End` guarantees a gapless, overlap-free partition of time across spring-forward (23h days, non-existent local times) and fall-back (25h days, ambiguous local times firing once rather than twice). Validated `*time.Location` values are cached in a `sync.Map` keyed by IANA name so hot-path queries avoid reparsing tzdata without caching invalid inputs.
- **Leaderboard integration**: `pkg/online/leaderboard/selfhost.Board` adds optional `at` and `tz` YAML fields (disallowed on `allTime` boards) and delegates `periodAt`, `previous`, and `aligned` to `schedule.Reset`. `selfhost.Period.Start` and `End` are normalized to UTC instants to preserve the existing HTTP/OpenAPI RFC 3339 UTC contract. When `at` and `tz` are omitted, default boards reproduce midnight-UTC period IDs and bounds identically, keeping stored period files and SQL rows valid.
- **Static validation in `game check`**: `pkg/tooling/assetcheck` checks `schedule.yaml`, `schedule.yml`, `*.schedule.yaml`, and `*.schedule.yml` via `schedule.Load` and additionally checks for duplicate event IDs across multiple schedule files under the same project root.

## Alternatives considered

- **Placing schedules in `pkg/online/liveops`**: Rejected because `pkg/online/liveops` imports NSGo `core` and `cloud`, which would pull windowing/platform dependencies into dedicated servers and `cmd/leaderboardd`.
- **Supporting cron expressions in `schedule.yaml`**: Rejected because arbitrary cron rules complicate stable period IDs, DST ambiguity handling, and leaderboard alignment without solving the common liveops cases (`day`, `week`, `month`, and explicit event windows).
- **Allowing `"Local"` or offset-less event timestamps**: Rejected because host-dependent timezones break deterministic agreement between game servers, leaderboard daemons, and clients across regions and containers.
- **Computing `selfhost` periods with `start.Add(24 * time.Hour)`**: Rejected because fixed durations drift by an hour across DST transitions when a board uses a DST-observing zone such as `America/New_York`.

## Consequences

- Benefits: Games, dedicated servers, and `leaderboardd` share one core-free, DST-safe wall-clock schedule model with embedded `time/tzdata` and static `game check` validation; existing UTC-midnight leaderboard configs and stored periods continue working without migration.
- Costs: Importing `time/tzdata` adds the embedded IANA timezone database (~450 KB uncompressed) to binaries that link `pkg/online/liveops/schedule` or `pkg/online/leaderboard/selfhost`. Changing an existing leaderboard's `at` or `tz` shifts future period boundaries without migrating previously stored period IDs, matching the existing behavior for changing `reset` or `weekStart`.
