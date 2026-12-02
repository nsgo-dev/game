### Added

- `pkg/online/leaderboard/selfhost`: added the `Ranker` interface (`Submit`, `Top`, `Around`, `Rank`, `Friends`, `Total`, `DropPeriod`), `RankSubmission`, `RankResult`, `RankFilter`, `Options.Ranker`, and `MemoryRanker` (`NewMemoryRanker`) to separate ranking from persistence (#1680).
- `pkg/online/leaderboard/selfhost/sqlstore`: implemented `selfhost.Ranker` in SQL with schema version 4 (`leaderboard_rank_desc` / `leaderboard_rank_asc` directional indexes with `COLLATE "C"` on Postgres, `leaderboard_period_counts` maintained by triggers), single-statement atomic upserts (`best`, `set`, `increment`, `decrement`), keyset `Around` queries, disjoint-interval `Friends` ranking, and live cross-process visibility of scores, deletes, hidings, and manual resets (#1680).
- `pkg/online/leaderboard/selfhost/storetest`: added the `Ranker` conformance suite (`storetest.Run`), exercised against `MemoryRanker`, SQLite (`sqlitestore`), and Postgres (`pgstore`), plus a two-OS-process Postgres concurrency test and million-entry SQL benchmarks (#1680).

### Changed

- `pkg/online/leaderboard/selfhost`: `Service` now delegates ranking directly to `Options.Store` / `Options.Ranker` when it implements `Ranker` (such as `sqlstore.Store`), avoiding loading all records into memory at startup and allowing multiple `leaderboardd` processes to serve the same board against Postgres (#1680).
