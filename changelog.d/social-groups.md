### Added

- `pkg/online/social`: groups and clans that outlive a session, with owner, admin, member, request and ban roles, open or approval-only membership, member and per-account limits, case-folded unique names, search by name prefix, language and member count, group notifications and chat channels, persisted in memory, SQLite and Postgres (social schema version 2) and served under `/v1/groups`; `social.AsServer` lets game code bypass role checks (#1685).
