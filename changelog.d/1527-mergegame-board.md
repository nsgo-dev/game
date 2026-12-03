### Added

- `game/mergegame`: generators (`ParseGenerators`, energy, charges, recharge and weighted outputs), orders (`ParseOrders`, level, items, coins and XP) and board state (`ParseBoard`, `EncodeBoard`) as versioned YAML formats, with `Check` methods that refuse items no chain has, and a `Board` that moves, merges and swaps items, locks and unlocks cells, sells with an undo of the last sale, fills orders and taps generators against `idle.Meter` energy and charges that refill while the game is closed (#1527).

### Changed

- `game/mergegame`: `Parse` and `Document.Validate` errors are `*loaderr.Error` values that name the field, its line and a fix (#1527).
