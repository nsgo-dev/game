### Added

- `pkg/online/leaderboard/selfhost`: operator routes on the admin listener (`Service.AdminRoutes`, served by `leaderboardd` when its configuration has an `admin:` block) to list boards with their entry counts, read a period's entries with hidden ones marked, delete an account's entries from one period or all of them, hide and unhide an account, and reset a board, each behind a `leaderboard.*` permission and audited; the OpenAPI description lists them (#2655).
- `pkg/online/leaderboard/selfhost`: `Service.DeleteAccount`, `Hide`, `Unhide`, `HiddenAccounts` and `ResetBoard`, which change the in-memory ranking at once and persist through the store. A hidden account is left out of every other player's pages, with the ranks below it closing up, and still sees its own entry; `TopAs` and `FriendsAs` take the viewing account. A manual reset of a daily, weekly or monthly board begins a period whose ID is the reset's UTC time (`20261125T163000Z`) and keeps the period it ended as the previous one; a reset of an all-time board removes every entry (#2655).

### Changed

- `game/pkg/online/leaderboard/selfhost`: `Store` gains `DeleteAccount`, `LoadAdmin`, `SaveHidden`, `DeleteHidden` and `SaveReset`, so a store of your own must implement them. `FileStore` keeps the hidden accounts and manual resets in `_admin.yaml`, a new versioned YAML format (#2655).
- `game/pkg/online/leaderboard/selfhost/sqlstore`: the SQLite and Postgres stores keep hidden accounts and manual resets in two new tables, `leaderboard_hidden` and `leaderboard_resets`; `SchemaVersion` is 3, migrated from versions 1 and 2, and an older build refuses a migrated database (#2655).

### Fixed

- `pkg/online/leaderboard/selfhost`: `FileStore` refused to save the scores of a monthly board, whose period IDs (`2026-11`) it did not accept (#2655).
