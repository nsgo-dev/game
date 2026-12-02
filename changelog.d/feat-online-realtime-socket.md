### Added

- `game/pkg/online/realtime`: add authenticated realtime WebSocket service (`Service`, `Handler` with `GET /v1/socket`, `GET /v1/notifications`, and `DELETE /v1/notifications/{id}`), versioned JSON envelope (`{v, type, id, body}`), online status fan-out with follow caps and optional `FriendLister` auto-follow, multi-device and duplicate-session policies, reserved negative notification codes, and cross-process `Bus` (`MemoryBus`) (#1686).
- `game/pkg/online/realtime/sqlstore`, `game/pkg/online/realtime/sqlitestore`, `game/pkg/online/realtime/pgstore`, `game/pkg/online/realtime/storetest`: add SQLite and PostgreSQL persistent notification stores, contract test suite, and PostgreSQL `LISTEN/NOTIFY` cross-replica `Bus` over `pgx/v5` (#1686).
- `game/pkg/online/realtime/client`: add reconnecting native and `GOOS=js` realtime WebSocket and HTTP notification inbox client with non-blocking game-loop `Poll`/`Drain` (#1686).
- `game/pkg/online/backend`: add `Backend.MountRealtime` to mount a realtime service handler directly onto `/v1/socket` and `/v1/notifications` (#1686).

### Changed

- `game/pkg/online/realtime`: replace the initial in-memory `Store` struct with the `Store` interface (`MemoryStore`, `sqlstore`, `sqlitestore`, `pgstore`), change `Notification.Code` from `string` to `int` with codes below `0` reserved for built-in events, and move notification delivery onto `Service.Notify` (#1686).
