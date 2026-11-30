### Added

- `gameserver.Host` drives one server transport end to end: it applies the peer-event, packet, guard and room-delivery order, starts one match for every running room through `Runner.Start` and stops it when the room ends or stays empty past `IdleTimeout`; `Runner.Start` adds a match at run time and returns a stop function that waits for its current tick, and `Rooms.Get` returns an open room by ID (#1318).
