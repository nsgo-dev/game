### Fixed

- `pkg/online/gameserver`: `Matchmaker.Expire` takes the queue lock, so it is safe beside concurrent `Enqueue` and `Match`; `Enqueue` refuses a party larger than one team again; and a team match never leaves a player out of `Matchup.Teams`: the default rule only adds a party the teams can still hold, and a room a custom rule returns that cannot be split is not formed (#1322).
- `pkg/online/leaderboard/selfhost`: the configuration refuses an unknown `operator`, a `metadataMaxBytes` outside 0 to 4096, and a `set`, `increment` or `decrement` board without `validation: signed` again, so a client can no longer submit arbitrary score changes (#1681).
- `pkg/online/leaderboard/selfhost/sqlstore`: the SQLite and Postgres stores keep each record's subscore and metadata (schema version 2, migrated from version 1), break best-score ties by subscore, and store the result of a `set`, `increment` or `decrement` board instead of keeping the higher score, so those boards survive a restart.
