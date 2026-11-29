### Fixed

- `game/pkg/online/gameserver`: `Rooms.Claim` consumes a reservation in the same locked step that admits the peer, so a concurrent `Join` can no longer take the reserved seat, a claim refused by the match handler keeps its reservation, and the handler's `JoinAttempt` receives the reservation's account (#1691).
- `game/pkg/online/gameserver`: `Room.Signal` reads the match handler under the room's lock, fixing a data race with `SetHandler` (#1690).
