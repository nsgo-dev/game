### Added

- `examples/netarena`: networked multiplayer arena example with a playable NSGo client, dedicated server (`cmd/server`) wired through `gameserver.Host`, bilingual guides, and integration tests over loopback, real WebSocket, real UDP, and 16 concurrent clients across 4 rooms (#1318).
- `gameserver.Host`: add `OnEvent` callback so servers can observe peer join/leave/resume events in the host loop's fixed drain order (#1318).

### Fixed

- `gameserver.Host`: stop a room's hosted match when `Rooms.Tick` or `Rooms.Close` removes the room before `IdleTimeout` expires (#1318).
