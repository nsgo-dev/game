### Added

- `pkg/online/admin`: add core-free `Registry`, `CommandHandler`, `Options.Commands` / `ListenOptions.Commands`, `GET /admin/v1/commands` and `POST /admin/v1/run` with per-command permission checks, CSRF enforcement, `X-Admin-Reason` support and `admin.run` / `admin.denied` audit records, plus dedicated-server permissions `PermServerKick`, `PermServerBroadcast`, `PermServerDrain` and `PermServerReload` (#1328).
- `pkg/online/gameserver`: add `RegisterAdminCommands` built-ins (`rooms`, `kick`, `broadcast`, `drain`, `tables reload`, `version`) and an optional `admin:` block in `server.yaml` (`gameserver.Config.Admin`), wired into `examples/dedicatedserver` (#1328).

### Changed

- `pkg/online/admin`: grant `server.kick` to the built-in `moderator` role (#1328).
- `pkg/tooling/gamedebug`: back `Console`'s registered commands with the shared `admin.Registry` while keeping existing console behavior and release-build stubs unchanged (#1328).
