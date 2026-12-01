# Agent Note: Hardware gamepad rumble, per-player haptics routing, and versioned haptics persistence

Status: implemented

## Problem

`input.Haptics` previously emitted controller motor updates only through its optional `GamepadRumble` test seam callback, never calling NSGo's `gamepad.Rumble` / `gamepad.StopRumble`. It also had no concept of an assigned controller or `input.Player`, so local multiplayer games could not route rumble to individual players' pads or fall back to phone haptics for touch players. In addition, `Haptics.Play` ignored reduced `VibrationScale` values above 0, `Haptics.Save`/`Load` persisted only `Enabled` as a raw boolean string (dropping the vibration scale), and `Players.SetPaused` did not pause player haptics (#1491).

## Decision

`pkg/input` is a Stable package, so all additions to `Haptics`, `RumblePreset`, `Players`, and `Player` are strictly additive and preserve existing standalone `Haptics` behavior.

### Hardware gamepad routing and override precedence

- `Haptics.SelectGamepad(id)` / `ClearGamepad()` / `GamepadID()` target a specific controller on a standalone `Haptics`.
- `Haptics.For(player)` returns a cached child `*Haptics` stored in both a lookup map (`byPlayer`) and an insertion-ordered slice (`children`) on the root `Haptics` so `Update(dt)` and `StopRumble()` iterate deterministically.
- `Players.Haptics()` lazily creates a root `Haptics` bound to `Players`' `WatchGamepads` scope (and rebinds it if `WatchGamepads` is called afterward), `Players.SetHaptics(h)` attaches an existing root `Haptics`, and `Player.Haptics()` delegates to `p.players.Haptics().For(p)`.
- When a `Haptics` targets a controller (via `SelectGamepad` or a bound `Player` with `GamepadID` and `!FallbackActive`), `Rumble` / `PlayPattern` / `PlayPreset` call NSGo's `gamepad.Rumble(cx, padID, low, high, duration)` and `gamepad.StopRumble(cx, padID)` on silent steps, completion, pause, disable, mute, pad reassignment, backgrounding, or disposal, and suppress mobile `PlayHaptic` pulses. Setting `GamepadRumble` overrides hardware dispatch.
- When a player-bound `Haptics` has no assigned controller (or is in `DisconnectPolicy.FallbackToKeyboardTouch` fallback), rumble patterns emit mobile `core.Scope.PlayHaptic` pulses (and invoke `OnHaptic`, falling back to the root's `OnHaptic`) without calling `gamepad.Rumble`.
- Standalone unassigned `Haptics` keep the existing contract (mobile `PlayHaptic` pulses plus optional `GamepadRumble` callback) so existing callers and tests stay unchanged.

### Strength scaling, presets, pause, and storage

- `Haptics` keeps `SetVibrationScale` / `VibrationScale` (introduced in [player camera and control settings](2026-11-28-player-camera-control-settings.md)) rather than an exported `Strength` field so zero-value `Haptics` literals stay at full strength (1). Internally it stores `scaleSet bool` + `scale float32` instead of `1 - attenuation` to eliminate IEEE-754 float32 rounding drift (e.g. `0.3` round-tripping as `0.29999995`).
- `Haptics.Play(kind)` maps impact haptics down a weight level when `VibrationScale` is reduced (`Heavy`: `<0.35 -> Light`, `<0.7 -> Medium`; `Rigid`: `<0.35 -> Soft`, `<0.7 -> Medium`; `Medium`: `<=0.5 -> Light`) while staying silent at 0.
- `RumblePreset.Steps()` returns a fresh `[]RumbleStep` slice for `PresetHit`, `PresetHeavyHit`, `PresetExplosion`, and `PresetEngine` (and `nil` for unknown presets); `PlayPreset` delegates to `Steps()`.
- `Haptics.SetPaused(true)` and `Players.SetPaused(true)` immediately stop active rumble on the root and every per-player child and suppress new feedback until unpaused.
- `Haptics.Save` writes deterministic versioned JSON (`{"version":1,"enabled":...,"scale":...}`) using `encoding/json` (already imported by `pkg/input/storage.go`, adding no new dependencies). `Haptics.Load` decodes versioned JSON with `DisallowUnknownFields()` and range validation (wrapping errors with `loaderr.Locate`), while continuing to accept legacy `"true"`/`"false"` boolean strings.

## Alternatives considered

- **Add an exported `Strength float32` field on `Haptics`**: rejected for the same reason `VibrationScale` is unexported in [player camera and control settings](2026-11-28-player-camera-control-settings.md) — a struct literal `&input.Haptics{Enabled: true}` would default to 0 and go silent, and adding a second getter/setter pair beside `SetVibrationScale`/`VibrationScale` would duplicate the Stable API.
- **Rumble all connected controllers on an unassigned `Haptics`**: rejected because in local multiplayer or touch-first play on a device with a paired controller, rumbling every pad or an arbitrary pad would vibrate the wrong player's controller.
- **Export package-level `[]RumbleStep` vars for presets**: rejected because `PresetHit`..`PresetEngine` are already exported `RumblePreset` constants in a Stable package, and package-level slices are mutable; `RumblePreset.Steps()` returns a fresh slice without breaking compatibility.
- **Switch phone patterns to `core.Scope.PlayHapticPattern`**: rejected because `core.Environment.HapticPatterns` is opt-in (false by default) and existing tests and `OnHaptic` callbacks expect `core.Scope.PlayHaptic` pulses.

## Consequences

- **Benefits**: Local multiplayer and single-player games get real hardware controller rumble via NSGo's `gamepad.Rumble`/`StopRumble` with per-player pad isolation, automatic touch/fallback phone haptics, scaled phone impacts, `loop.OnPause`-ready pausing through `Haptics.SetPaused` or `Players.SetPaused`, and lossless JSON persistence of both `Enabled` and `VibrationScale`.
- **Costs and limits**: Games using `Players.Haptics()` still call `players.Haptics().Update(dt)` (or `haptics.Update(dt)`) in `game.Loop.Update` to advance multi-step patterns, because `Players.Step()` does not take `dt`. Rebinding a `Players`-owned `Haptics` scope follows `WatchGamepads(cx)`; a caller-supplied `Haptics` passed to `SetHaptics` retains its own scope.
