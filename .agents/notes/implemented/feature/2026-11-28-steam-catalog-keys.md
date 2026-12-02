# Agent Note: Steam catalog keys

Status: implemented

## Problem

Steamworks achievements and leaderboards could not be declared in the shared YAML catalogs. Games had to keep store-specific IDs outside the online packages even though the runtime already had Steam presence support.

## Decision

Achievements add a `steam` service and platform ID. Leaderboards add a `steam` provider and board ID with the same strict identifier validation and duplicate checks as existing stores. Existing version-1 files remain valid and unchanged when the fields are omitted.

## Alternatives considered

Keeping Steam IDs in a parallel file would split catalog validation and make migration harder. Bumping the file version would reject existing catalogs unnecessarily because the new field is optional. Keeping Steam IDs in custom fields would avoid a schema change but hide them from the shared validation and catalog tooling. All three were rejected in favor of optional version-1 keys.

## Consequences

Catalogs can declare Steam IDs in version 1 files, and [Steamworks ISteamUserStats reporting and v2 achievement/leaderboard catalogs](2026-12-01-steam-user-stats-v2.md) builds on this by adding version 2 structured Steam settings (`stat`/`thresholds`, `sort`/`display`/`upload`), automatic Steam selection when `steamworks.Current()` is open, and native purego reporting. `ProviderSteam` stays appended after `ProviderMiniGame`, so the existing providers keep their values.
