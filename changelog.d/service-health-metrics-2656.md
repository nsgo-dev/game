### Added

- `game/cmd/accountsd`, `game/cmd/cloudsaved`, `game/cmd/leaderboardd`: an optional `metrics` address in each daemon's configuration serves `GET /healthz`, `GET /readyz` (a database ping) and Prometheus `GET /metrics` on a listener of its own, with requests by route and status and their latency, sign-ins and failures and open sessions, live cloud save slots and stored bytes, and entries per leaderboard (#2656).
- `game/online/servicehealth`: the deployment endpoints shared by the game server and the daemons, with `Health.Register` to mount them on another listener, `Requests` to count a handler's requests by route and status, and `AuditCollector` for dropped audit records (#2656).
- `game/online/accounts/sqlstore`, `game/online/cloudsave/sqlstore`: `Store.Stats` counts accounts and sessions, and live slots and stored bytes (#2656).
