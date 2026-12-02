# Agent Note: Epic Online Services purego binding, v3 catalogs and adapters

Status: implemented

## Problem

Although [Epic Online Services boundary](2026-11-28-epic-online-services-boundary.md) established the asynchronous `eos.Driver` / `eos.Platform` contract, desktop games shipping on the Epic Games Store still lacked a pure-Go EOS SDK binding, `game.yaml` configuration, Developer Authentication Tool login, an in-process `FakeDriver`, `epic` catalog keys in achievements and leaderboards, and adapters for `achievements`, `leaderboard`, and `presence`.

## Decision

Bind the desktop EOS C SDK through `purego` (no cgo or hand-written C) behind `eos.Open` / `eos.Current`, extend `eos.Driver` only via optional interfaces so existing drivers keep compiling, bump the `achievements` and `leaderboard` YAML schemas to version 3 with lossless v1/v2 compatibility, add an optional `eos` section to `game.yaml`, and wire `achievements.EOS`, `leaderboard.ProviderEpic`, and `presence.Epic`.

### Purego ABI and callback lifetime contract

- `pkg/online/eos` loads `libEOSSDK-Mac-Shipping.dylib` (executable dir and `../Frameworks`), `libEOSSDK-Linux-Shipping.so` (executable dir and `lib64`), or `EOSSDK-Win64-Shipping.dll` (executable dir) on desktop targets, and compiles an `ErrUnavailable` stub on web/mobile targets.
- Because `purego.NewCallback` allocates from a fixed process-wide trampoline pool (~2000 slots, never freed), `driver_desktop.go` allocates a single process-wide `sync.Once` trampoline taking `unsafe.Pointer` (avoiding `uintptr` -> `unsafe.Pointer` conversions under `go vet` `unsafeptr`). Every EOS callback info struct starts with `{ EOS_EResult ResultCode; void* ClientData; }`, so the trampoline dispatches by integer `ClientData` token looked up in a mutex-protected registry. Never pass Go pointers as `ClientData`, and purge all entries belonging to a driver's owner ID in `Close()` so late SDK callbacks cannot fire after shutdown.
- `eos.Open` registers the shared platform in `eos.Current()`, schedules `Tick()` on `cx.RequestAnimationFrame` on the engine goroutine, and clears `Current()` and notifies `OnClose` listeners when `Close()` or scope disposal runs.
- Existing `eos.Driver` stays unchanged; developer auth (`AuthDriver`), direct stat ingestion (`StatsDriver`), and rich text + join info presence (`RichPresenceDriver`) are additive optional interfaces implemented by both `desktopDriver` and `eos.FakeDriver`.

### YAML v3 catalog schemas and game.yaml

- `pkg/online/achievements` bumps `CurrentVersion` from 2 to 3 (`MinVersion = 1`, `ProgressVersion = 1`), adding `Epic Service = "epic"` and `Platforms.Epic` (`EpicTarget{Achievement, Stat}`). Bare scalar `epic: ID` encodes back as a scalar; `platforms.epic` is refused in `version: 1` and `version: 2` files.
- `pkg/online/leaderboard` bumps `CurrentVersion` from 2 to 3 (`MinVersion = 1`), appending `ProviderEpic` last so prior enum values stay unchanged, and adding `Board.Epic` (`EpicBoard{ID, Stat}`). Bare scalar `epic: ID` encodes back as a scalar; `epic` is refused in `version: 1` and `version: 2` catalogs.
- `pkg/project` adds an optional `eos` block in `game.yaml` (version 1, regenerated in `website/public/schemas/game.v1.json`) and `File.EOSConfig()` returning an `eos.Config`.

### Adapters and non-blocking engine-goroutine semantics

- `achievements.EOS(cx, platform)` implements `stepReporter`: when `Platforms.Epic.Stat` is set it ingests each unacknowledged step delta (`steps - prevSteps`) via `IngestStat` and calls `UnlockAchievement` on completion; otherwise it uses `UnlockAchievement` / `ProgressAchievement`. `ServiceFor` and `SignIn` select `Epic` on desktop when `eos.Current()` is open and no `steamworks.Client` is open.
- `leaderboard.Service` selects `ProviderEpic` on desktop when `eos.Current()` is open (without an open Steamworks client) or when pinned via `WithEOSPlatform`. `Submit` writes to `b.Epic.EffectiveStat()`, `Scores` queries global and friends ranges via `QueryLeaderboard`, and `Show` returns `ErrUnsupported` because EOS has no standalone leaderboard overlay dialog.
- `presence.Epic` (`presence.NewEpic`) dispatches `SetRichPresence` and `ClearPresence` asynchronously without blocking the engine goroutine (blocking would deadlock because `eos.Platform.Tick` runs on that same goroutine). Absent, closed, or unauthenticated EOS platforms return `ErrUnavailable` so `presence.Manager` degrades gracefully alongside Steam and Discord.

## Alternatives considered

- **Allocating one `purego.NewCallback` per async EOS request**: Simpler than a token registry, but leaks callback slots permanently and panics after ~2000 requests in a long-running session. Rejected in favor of one shared trampoline + integer token registry.
- **Adding new methods directly to `eos.Driver`**: Avoids interface assertions, but breaks any external `eos.Driver` implementation or test double. Rejected in favor of optional `AuthDriver`, `StatsDriver`, and `RichPresenceDriver` extensions.
- **Blocking inside `presence.Epic.Set` until the EOS presence callback completes**: Matches synchronous `Provider.Set` error delivery, but deadlocks whenever a game calls `Manager.Update` on the engine goroutine because EOS callbacks only dispatch during `Tick` on that same goroutine. Rejected in favor of non-blocking dispatch plus `EpicConfig.OnError`.
- **Reusing `version: 2` for `epic` keys**: Avoids a schema bump, but breaks the contract that older tools refuse catalogs carrying newer store keys and contradicts #1770's schema version bump requirement. Rejected in favor of `CurrentVersion = 3` with lossless v1/v2 loading.

## Consequences

- **Benefits**: Desktop games reach Epic Games Store achievements, stat-backed progress, stat-backed global/friends leaderboards, and rich presence + join info in pure Go with zero cgo, deterministic `-race` fake-driver coverage, and lossless v1/v2/v3 YAML catalogs.
- **Costs**: Adding internal mutex and close-subscriber fields makes `eos.Platform` non-comparable (recorded under `### Changed` in `changelog.d/`), and `presence.Epic` reports async EOS rejection errors via `EpicConfig.OnError` rather than as the synchronous return value of `Set`.

Related notes: [Epic Online Services boundary](2026-11-28-epic-online-services-boundary.md), [Steamworks ISteamUserStats reporting and v2 achievement/leaderboard catalogs](2026-12-01-steam-user-stats-v2.md).
