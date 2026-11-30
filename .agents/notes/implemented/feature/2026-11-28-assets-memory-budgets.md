# Agent Note: Automatic asset memory budgets

Status: implemented

## Problem

`debug.MemoryTracker` already drives the debug overlay and [MCP performance readouts](2026-11-24-mcp-performance-readouts.md), but `assets.Manager` never reports its loaded values to it. Games must decode image dimensions themselves, call `Track` after every asynchronous load, replace entries after every reload, and remove exactly the same entries on release. Missing any of those lifecycle paths leaves the profiler empty or permanently stale, which makes per-scene and total memory budgets ineffective.

## Decision

`assets.NewManager` accepts `WithMemoryTracker` and `WithOnBudget`. A group tracks each asset only after that asset loads successfully, keys it by group and asset name, replaces its size after a successful reload, and releases group entries on failure, `Release`, `Reset`, disposal, and a `SetFS` that mounts a different file system. Setting the file system already mounted keeps the entries, comparing map file systems such as `fstest.MapFS` by identity because `==` on them panics. `SetFS` does not itself discard loaded values; callers release and load again to populate tracking from the new file system.

Atlases and images use decoded RGBA dimensions rather than encoded file lengths. `sprite.Atlas` preserves `meta.size` as `PageWidth` and `PageHeight`; URI-backed loads also obtain the actual image dimensions through `core.Scope.ImageSize`, which an atlas without `meta.size` takes as its page size, while inline image data is measured with `image.DecodeConfig`. Reloaded inline data takes precedence over old atlas metadata. Raw bytes use their exact length, and custom values use the existing `GroupStats` sizing rules unless `AddCustomSized` supplies an explicit decoded size.

NSGo v0.4.0 exposes `audio.Sound.Duration` but no decoded frame or channel layout, so sound tracking uses the same 44.1 kHz, 16-bit stereo PCM estimate as `GroupStats`. The estimate can be replaced with platform-reported decoded bytes when NSGo exposes them without changing the manager API.

Budget notification compares usage immediately before and after each tracking replacement. A group callback fires only on a within-budget to over-budget transition, and a separate callback with an empty group name covers the total budget. Loads continue after either callback. Release-build stubs retain `PrefetchImage` and make every tracking and notification call a no-op, so dimension queries and accounting do not add release-only work.

## Alternatives considered

- **Keep manual `MemoryTracker.Track` calls**: this avoids coupling `assets` to `debug` and lets games choose their own size formulas, but it leaves the default profiler empty and requires every caller to reproduce asynchronous load, failure, reload, and release handling correctly. The manager already owns those transitions, so it is the reliable place to account for them.
- **Derive tracker entries from `GroupStats`**: reusing `EstimateAtlasBytes` and `assetStats` would avoid new size helpers, but those estimates deliberately include atlas JSON, encoded inline data, and frame-extent fallbacks. They do not satisfy the tracker's decoded-page contract and cannot provide reliable once-per-crossing notifications at the moment a replacement occurs.
- **Add exact decoded PCM metadata to NSGo first**: platform-reported frames and channels would be more accurate than a duration-based estimate, but changing and releasing the upstream audio API is not required for the other asset kinds and would expand this issue's dependency surface. The estimate remains isolated in `trackSoundMemory` for a later exact implementation.

## Consequences

- **Benefits**: Existing overlays and MCP readouts receive real per-group and per-kind usage without game-side bookkeeping. Repeated loads do not double-count, failed operations preserve a consistent previous state, and debug-only measurement stays out of release binaries.
- **Costs and known limits**: `assets` now has debug and release variants of its memory integration that must remain signature-compatible. Sound sizes are estimates until NSGo reports decoded layout, and custom structured values still need `MemoryBytes` or `AddCustomSized` for exact accounting. `SetFS` deliberately untracks without releasing values, so callers must perform the documented release/load cycle before expecting new entries.

## Verification

The regression tests cover mixed atlas/image/sound/bytes/custom loads, idempotent loads, partial-load failure, release/reset/SetFS cleanup, hot and synchronous reload replacement, failed-reload preservation, exact budget boundaries, once-per-crossing callbacks, and release-tag no-ops. Verification uses `go tool nsgo test ./pkg/assets`, `go tool nsgo test ./pkg/assets -- -tags release`, `go tool nsgo test ./pkg/sprite`, `go tool nsgo check`, `go tool nsgo test`, `go run ./tools/changelog check`, and `bun run verify-notes`.
