### Added

- `game/pkg/online/steamworks`: bind Steamworks `ISteamUserStats` (achievements, INT/FLOAT/AVGRATE stats via `Client.Stats()`, `StoreStats`/`StoreStatsAsync`, and leaderboards) and `ISteamFriends::GetFriendPersonaName` through purego, with full in-process `FakeDriver` support (#1764).
- `game/pkg/online/achievements`: add `Steamworks(cx, client)` batched `StoreStats` reporter mapping stepped achievements to Steam `INT` stats and `IndicateAchievementProgress` thresholds, and auto-select `Steam` in `ServiceFor` and `SignIn` when a shared `steamworks.Client` is open on desktop (#1764).
- `game/pkg/online/leaderboard`: wire `ProviderSteam` into `ProviderFor` and `Service` (`SignIn`, `Submit`, `SubmitWithDetails`, `Scores` for global/around-player/friends with persona names, `Show`, `WithSteamClient`) when a shared `steamworks.Client` is open on desktop (#1764).
- `game/pkg/online/steam`: add `NewClientDriver` bridging a shared `*steamworks.Client` into `steam.Driver`, plus `GetStatInt`, `GetStatFloat`, `UpdateAvgRateStat`, and `IndicateAchievementProgress` on `Platform` (#1764).

### Changed

- `game/pkg/online/achievements`: bump `CurrentVersion` from 1 to 2 (`MinVersion = 1`, `ProgressVersion = 1`) and change `Platforms.Steam` from `string` to `SteamTarget` supporting bare string shorthand and version-2 `{achievement, stat, thresholds}` mappings while remaining lossless for version-1 files (#1764).
- `game/pkg/online/leaderboard`: bump `CurrentVersion` from 1 to 2 (`MinVersion = 1`) and change `Board.Steam` from `string` to `SteamBoard` supporting bare string shorthand and version-2 `{name, sort, display, upload}` mappings while remaining lossless for version-1 catalogs (#1764).
- `game/pkg/online/steam`: add an internal mutex to `Platform` for thread-safe stat/achievement calls, making `Platform` non-comparable (#1764).
