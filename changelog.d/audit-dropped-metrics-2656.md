### Added

- `game/online/admin`, `game/cmd/accountsd`, `game/cmd/cloudsaved`, `game/cmd/leaderboardd`: `admin.Listen` attaches `servicehealth.AuditCollector` for its audit writer when `ListenOptions.Health` is a `*servicehealth.Health`, so `/metrics` and `GET /admin/v1/health` export `nsgo_audit_dropped_total` whenever `admin:` is configured (#2656).

### Fixed

- `game/cmd/accountsd`, `game/cmd/leaderboardd`: open the SQLite read-only probe handle (`sqlitestore.OpenReader`) when `admin:` is configured without `metrics:`, keeping `GET /admin/v1/health` off the store's single writer connection (#2656).
