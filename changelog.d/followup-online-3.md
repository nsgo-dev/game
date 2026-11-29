### Fixed

- `pkg/online/gameserver`: `Matchmaker.Expire` takes the queue lock, so it is safe beside concurrent `Enqueue` and `Match`; `Enqueue` refuses a party larger than one team again; and a team match never leaves a player out of `Matchup.Teams`: the default rule only adds a party the teams can still hold, and a room a custom rule returns that cannot be split is not formed (#1322).
