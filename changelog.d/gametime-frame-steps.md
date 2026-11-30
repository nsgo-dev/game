### Fixed

- `game/gametime`: `Clock.Step` keeps time shorter than an in-game minute in the new `Clock.Partial` field instead of dropping it, so a clock stepped once per frame advances instead of standing still (#1519).
