### Added

- `game/pkg/online/liveops`: web portal SDK adapters (`PokiSDK` and `CrazyGames.SDK` v3 on `js/wasm`), `NewPortal`, `BreakAsync` / `RewardedAsync`, overlapping break guard (`ErrPortalBusy`), hung-SDK timeout recovery, `DetectPortalProvider`, `ParsePortalProvider`, CrazyGames `muteAudio` / `Happytime` / `LoadingStart` support, and `PortalBridge` composition on top of `pkg/hostbridge` (#1766).
- `game/pkg/hostbridge`: composable `HoldPause`, `SuspendAudio`, and `OnEvent` lifecycle observer hooks so portal providers build on the existing web host contract without duplicating pause, mute, or gameplay state (#1766).
- `game/pkg/project`: optional `portal:` section in `game.yaml` (`provider: auto | none | poki | crazygames`, optional `scriptURL`) and regenerated `game.v1.json` schema (#1766).
- `game/pkg/online/achievements`: Newgrounds.io medal support via `achievements.Newgrounds`, `platforms.newgrounds`, and `achievements.NewgroundsReporter` over the Newgrounds.io v3 gateway (#1766).
- `game/pkg/online/leaderboard`: Newgrounds.io scoreboard support via `ProviderNewgrounds`, `newgrounds` board IDs, and `leaderboard.WithNewgrounds` (#1766).
- `examples/slidegem`: wired `liveops.Portal` on top of `hostbridge` with commercial breaks on restart, rewarded bonus-move continue on game over, and `portal: provider: auto` in `game.yaml` (#1766).
