### Added

- `pkg/online/gameserver`: `Rooms.SetCapacity` caps open rooms (`Capacity.MaxRooms`) and members across all rooms (`Capacity.MaxMembers`) and takes an optional busy callback; past a cap or while busy, `Create` and the join of a new member return `ErrServerBusy`, while members already in a room keep resuming. `Rooms.MemberCount` reports the admitted members (#1696).
