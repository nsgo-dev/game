### Changed

- `game/online/gameserver`: `Inspector` is the one admin inspection handler. `Inspector.Provider` (an `InspectProvider`) adds `/admin/v1/matches`, `/admin/v1/rooms` and `/admin/v1/peers` JSON views, `/admin/v1/pprof/profile?seconds=N` records a CPU profile, and the `/admin/v1/pprof/` routes are served only when `Inspector.Pprof` is true (#1699).

### Removed

- `game/online/inspect`: the standalone inspection handler added earlier in this cycle; mount `gameserver.Inspector` with an `InspectProvider` instead (#1699).
