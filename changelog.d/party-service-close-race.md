### Fixed

- `game/online/social`: `PartyService.Close` no longer races a concurrent cross-replica party call, and `Create` refuses with `ErrPartyFull` once the leader belongs to `PartyOptions.MaxPartiesPerAccount` (default 8) of the replica's parties, so one account cannot exhaust the replica's party table (#3041).
