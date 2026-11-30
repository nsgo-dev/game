### Added

- `gameserver.Rooms.QuickJoin` places a peer in the fullest public, unprotected room of a configured mode with a free seat or opens one when every room is full, serialized so a burst of players fills rooms instead of opening one each, with `Rooms.Modes` capacity and late-join policy, `ErrUnknownMode` and `ErrNoCapacity` (#1321).
