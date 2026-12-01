### Added

- `game/pkg/input`: wire `Haptics` to NSGo's `gamepad.Rumble`/`StopRumble` by default for assigned controllers (keeping `GamepadRumble` as an override), add `Haptics.SelectGamepad`/`ClearGamepad`/`GamepadID`, `Haptics.For`, `Players.Haptics`/`SetHaptics`, `Player.Haptics`, and `RumblePreset.Steps`, route padless or fallback players to mobile `PlayHaptic` pulses, step down `Play` impact haptics with `VibrationScale`, forward `Players.SetPaused` to player haptics, and persist `VibrationScale` alongside `Enabled` in versioned JSON via `Haptics.Save`/`Load` (#1491).
