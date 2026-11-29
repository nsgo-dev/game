### Added

- `pkg/ai`: `SmartObjects`, a deterministic registry of world objects with tagged interaction slots: `FindInRadius` returns free matching slots in object and slot order, `Claim`/`Use`/`Release` keep a slot to one agent, `Disable` releases every claim through the `SetOnReleased` callback, and `Snapshot`/`Restore` copy occupancy for saves (#1726).
