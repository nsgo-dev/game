# Agent Note: Web portal SDK adapters, game.yaml portal config, and Newgrounds medals and scoreboards

Status: implemented

## Problem

`liveops.Portal` previously defined only the provider-neutral break boundary ([Web portal break boundary](2026-11-28-web-portal-break-boundary.md)) without real `js/wasm` SDK adapters for Poki or CrazyGames, without `game.yaml` or page-host provider selection, without composition onto `pkg/hostbridge` ([Web host bridge contract](2026-11-29-web-host-bridge.md)), without an overlapping-break guard or recovery from SDKs that ignore context cancellation, and without Newgrounds.io medals or scoreboards in `achievements` and `leaderboard`.

## Decision

1. **Composable `hostbridge` holds (`pkg/hostbridge`)**: `Bridge` exposes `HoldPause() func()`, `SuspendAudio() func()`, and `OnEvent(func(string)) func()`. Host `pause`/`resume` and `mute`/`unmute` events use the same hold primitives internally, preserving the single-hold host event contract while allowing portal ad breaks, CrazyGames `muteAudio`, and game-side pauses to compose without clobbering each other.
2. **`PortalBridge` seam and `liveops.NewPortal` (`pkg/online/liveops`)**: Because `pkg/hostbridge` transitively imports `pkg/online/liveops` via `pkg/assets -> pkg/resource -> pkg/gameui`, `liveops` defines the small structural interface `PortalBridge` (`HoldPause`, `SuspendAudio`, `OnEvent`) that `*hostbridge.Bridge` satisfies directly with zero adapter code. `NewPortal` composes `PortalBridge` and `*input.Actions` into `PortalHooks`, forwards `loaded`/`gameplayStart`/`gameplayStop` in strict FIFO order on an on-demand worker, honors CrazyGames `muteAudio` via a dedicated audio suspension hold, and binds `Portal.Close` to `cx.Cleanup`.
3. **Hardened break lifecycle and `js/wasm` bindings**: `Break`/`Rewarded` and `BreakAsync`/`RewardedAsync` enforce one active break (`ErrPortalBusy`), run `Pause -> Mute -> ResetInput -> SDK -> Unmute -> Resume` in fixed order, race the SDK call against `ctx.Done()` so even a hung SDK cannot wedge the game, and grant rewards strictly when `err == nil && ctx.Err() == nil && granted`. On `js/wasm`, `pokiWebSDK` and `crazyGamesWebSDK` inject the portal script when absent, await `init()`, bind the portal lifecycle and ad APIs, and release `js.Func` callbacks safely when promises/ad callbacks settle (and on `Close()`). Off the web, any configured provider degrades to `PortalNone`.
4. **Versioned `game.yaml` config (`pkg/project`)**: `project.File` adds an optional `portal:` section (`provider: auto | none | poki | crazygames`, optional `scriptURL` refusing unsafe schemes and protocol-relative URLs), published in `website/public/schemas/game.v1.json`.
5. **Newgrounds.io v3 shared client (`pkg/online/internal/ngio`)**: `achievements` adds `Service` `Newgrounds` (`platforms.newgrounds`) and `NewgroundsReporter`, and `leaderboard` appends `ProviderNewgrounds` (`newgrounds`) and `WithNewgrounds`, sharing a pure-Go HTTP/fetch gateway client with optional AES-128-CBC payload encryption and automatic `ngio_session_id` query discovery on `js/wasm`. Both catalog keys are optional additions that keep existing version 1 and version 2 files valid.

## Alternatives considered

- **Importing `pkg/hostbridge` directly from `pkg/online/liveops`**: Rejected because `pkg/hostbridge -> pkg/assets -> pkg/resource -> pkg/gameui -> pkg/online/liveops` creates a Go import cycle. Structural `PortalBridge` breaks the cycle cleanly while letting callers pass `*hostbridge.Bridge` directly.
- **Replacing synchronous `Portal.Break(ctx)` with `Break(cx, done)`**: Rejected because changing the existing exported signature would be a breaking API change in `pkg/online/liveops`. Keeping `Break`/`Rewarded` hardened and adding `BreakAsync`/`RewardedAsync` matches `CloudSyncer.SyncAsync` and stays backwards compatible.
- **Releasing `js.Func` immediately on `ctx.Done()` timeout**: Rejected because a late JS promise resolution after `Release()` throws `syscall/js: call of released function`. Releasing inside a `sync.Once` when the JS callback settles prevents both leaks and crashes.
- **Creating a public `pkg/online/newgrounds` package**: Rejected because medals and scoreboards already map onto `pkg/online/achievements` and `pkg/online/leaderboard`; keeping the HTTP gateway in `pkg/online/internal/ngio` avoids duplicating protocol code without expanding the public package surface.

## Consequences

- **Benefits**: Web games built on `hostbridge` (such as `examples/caverun`) adopt Poki and CrazyGames with a single `portal:` block in `game.yaml` and `liveops.NewPortal`, while native and test builds stay no-op. Newgrounds games reuse the standard achievements tracker and leaderboard catalog without hand-rolled HTTP glue.
- **Costs**: `PortalBridge` duplicates the three lifecycle event string constants (`loaded`, `gameplayStart`, `gameplayStop`) in `pkg/online/liveops` to avoid the import cycle; `portal_integration_test.go` verifies they stay in sync with `pkg/hostbridge`. Newgrounds medals are unlock-only, so partial percentages are acknowledged locally until reaching 100%.
