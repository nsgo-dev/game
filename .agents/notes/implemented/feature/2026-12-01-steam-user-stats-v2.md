# Agent Note: Steamworks ISteamUserStats reporting and v2 achievement/leaderboard catalogs

Status: implemented

## Problem

Although [Steam catalog keys](2026-11-28-steam-catalog-keys.md) added bare `steam` identifiers to achievements and leaderboards and [Steamworks shared client](2026-11-28-steamworks-client.md) established one process-wide purego client and callback pump, desktop games shipping on Steam still had no native `ISteamUserStats` adapter, no way to map stepped achievements to Steam `INT` stats and `IndicateAchievementProgress` thresholds, no batched `StoreStats` commits, no plain Steam stats API (`INT`, `FLOAT`, `AVGRATE`), and no `ProviderSteam` leaderboard submit/query wiring.

## Decision

Bind `ISteamUserStats` and `ISteamFriends::GetFriendPersonaName` on the shared `pkg/online/steamworks` client via an optional `UserStatsDriver` interface, bump the `achievements` and `leaderboard` YAML schemas to version 2 with lossless version 1 compatibility, and auto-select Steam on desktop whenever `steamworks.Current()` is open.

### Steamworks binding and callback contract

- `pkg/online/steamworks` defines an optional `UserStatsDriver` interface implemented by both `desktopDriver` (using purego flat C symbols for `ISteamUserStats_v013`/`v012`/`v011`/`SteamUserStats` and `ISteamFriends::GetFriendPersonaName`) and `FakeDriver`. Keeping `Driver` unchanged avoids breaking custom drivers.
- `Client.Stats()` exposes plain Steam stats (`GetInt`, `SetInt`, `GetFloat`, `SetFloat`, `UpdateAvgRate`, `Store`, `StoreAsync`).
- `Client` exposes both context-blocking methods (`StoreStats`, `FindOrCreateLeaderboard`, `FindLeaderboard`, `UploadLeaderboardScore`, `DownloadLeaderboardEntries`) and engine-goroutine callback methods (`StoreStatsAsync`, `*Async`, `OnAPICall`) so `achievements` and `leaderboard` issue non-blocking flat C calls synchronously and receive `UserStatsStored_t` and `SteamAPICallCompleted_t` from `Client.Pump()` without spawning per-call goroutines.
- `LeaderboardScoreUploaded_t` decoding respects `Client.CallbackPack()` (4-byte alignment on macOS/Linux, 8-byte alignment on Windows).
- `pkg/online/steam` adds `NewClientDriver(*steamworks.Client)` and optional extended stat methods on `Platform` without modifying `steam.Driver`.

### YAML v2 schemas and version 1 preservation

- `pkg/online/achievements` sets `MinVersion = 1`, `CurrentVersion = 2`, and `ProgressVersion = 1` (progress storage keeps version 1 because `reported.steam` already existed). `Platforms.Steam` becomes `SteamTarget{Achievement, Stat, Thresholds}` with strict `UnmarshalYAML` refusing unknown and duplicate keys. Bare scalar `steam: ACH_ID` encodes back as a scalar for lossless v1 round-trips; `stat` and `thresholds` are restricted to `version: 2`.
- `pkg/online/leaderboard` sets `MinVersion = 1` and `CurrentVersion = 2`. `Board.Steam` becomes `SteamBoard{Name, Sort, Display, Upload}` with strict `UnmarshalYAML`. Bare scalar `steam: board_name` encodes back as a scalar; `sort` (`desc`/`asc`), `display` (`numeric`/`seconds`/`milliseconds`), and `upload` (`keepBest`/`forceUpdate`, defaulting to `keepBest`) are restricted to `version: 2`.

### Reporting, batching, and provider selection

- `achievements.ServiceFor` and `leaderboard.ProviderFor` select `Steam` / `ProviderSteam` on desktop (`OSMacOS`, `OSWindows`, `OSLinux`) when `steamworks.Current()` is open and non-closed, and keep existing behavior otherwise (never overriding mobile, web, simulated, or mini-program environments).
- `achievements.Tracker` dispatches to an internal `stepReporter` extension so `achievements.Steamworks(cx, client)` receives the full `Definition`, previous acknowledged steps, and current steps without breaking the exported `Reporter` interface. It stages `SetStatInt` / `SetAchievement` / threshold-gated `IndicateAchievementProgress` and coalesces same-turn or reconnect-flush commits into a single in-flight `StoreStatsAsync` call. Failed or offline reports stay pending in `Tracker` for retry on `Flush` or reconnect.
- `leaderboard.Service` caches `FindOrCreateLeaderboard` handles per Steam client, supports `Submit` / `SubmitWithDetails` (up to 64 `int32` details), and adds `Query.AroundPlayer` alongside `Global` and `Friends`, populating `Entry.DisplayName` from `ISteamFriends::GetFriendPersonaName`.

## Alternatives considered

- **Adding `ISteamUserStats` methods directly to `steamworks.Driver`**: Simpler than a separate `UserStatsDriver` type assertion, but breaks any external `steamworks.Driver` test double unnecessarily. Rejected in favor of the additive `UserStatsDriver` extension.
- **Keeping `version: 1` for the new `steam` mapping keys**: Avoids a schema version bump, but violates the contract that older tools refuse files carrying newer structured fields and diverges from issue #1764's requirement for a schema version bump with backward-compatible loading. Rejected in favor of `MinVersion = 1`, `CurrentVersion = 2`.
- **Spawning goroutines inside `achievements` and `leaderboard` to await `Client.StoreStats` / `AwaitCall`**: Reuses only the context-based API, but introduces scheduling races against `nsgotest`'s synchronous frame stepping and unnecessary goroutine overhead on every frame. Rejected in favor of callback-based `*Async` delivery driven by `Client.Pump()`.

## Consequences

- **Benefits**: Desktop builds with `steamworks.Open` report achievements, stepped stat progress, threshold toasts, batched `StoreStats`, plain stats, and Steam leaderboards end-to-end with pure Go (`purego`), deterministic fake-driver tests, and lossless v1/v2 YAML round-trips.
- **Costs**: `Platforms.Steam` and `Board.Steam` change from `string` to struct types (`SteamTarget` and `SteamBoard`) in experimental packages, requiring callers that accessed those fields directly rather than through `Platforms.ID` / `Board.ID` to update.

Related notes: [Steamworks shared client](2026-11-28-steamworks-client.md), [Steam catalog keys](2026-11-28-steam-catalog-keys.md), [Steamworks stats boundary](2026-11-28-steam-stats-boundary.md).
