### Fixed

- `game/pkg/online/gameserver`: the default matchmaking rule checks `Must` and `MustNot` terms between every pair of tickets in a room, not only against the room's oldest ticket, and no longer places a ticket in two rooms when `Should` scores reorder the candidates (#1689).
