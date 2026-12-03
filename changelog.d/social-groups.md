### Added

- `pkg/online/social`: groups and clans that outlive a session, with owner, admin, member, request and ban roles, open or approval-only membership, member and per-account limits, case-folded unique names, search by name prefix, language and member count, group notifications and chat channels, persisted in memory, SQLite and Postgres (social schema version 2) and served under `/v1/groups`; `social.AsServer` lets game code bypass role checks (#1685).

### Changed

- `pkg/online/social`: `Group.ID` is a string, `Role` is a string (`"owner"`, `"admin"`, `"member"`, `"requested"`, `"banned"`), and `Group.Members` is the member count, with the accounts and their roles paged by `Service.Members` (#1685).
- `pkg/online/social/sqlstore`: `SchemaVersion` is 2, and `New` migrates a version 1 database by adding the group tables (#1685).

### Removed

- `pkg/online/social`: the in-memory `Groups` store and `NewGroups`; use the `Service` group methods (`CreateGroup`, `Join`, `Leave`, `Promote`, `ListGroups` and the rest), which persist through the service's store, with `NewMemoryGroupStore` for memory (#1685).
