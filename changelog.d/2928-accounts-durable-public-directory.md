### Added

- `online/accounts`: add `PublicProfileStore`, `NewPublicDirectoryWithStore`, `PublicDirectory.Delete`, and `Options.PublicDirectory`, backed by `MemoryStore` and `sqlstore` (schema version 4, `account_public_profiles` for SQLite and Postgres), so public profiles, case-insensitive username claims, display names, metadata, and rename cooldowns survive restarts and `DeleteAccount` atomically releases the deleted account's username (#2928).
