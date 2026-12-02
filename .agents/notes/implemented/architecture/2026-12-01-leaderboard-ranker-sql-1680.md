# Agent Note: SQL Ranker contract and schema v4 for self-hosted leaderboards

Status: implemented

## Problem

[SQL persistence for self-hosted leaderboards](2026-11-28-leaderboard-sql-stores-1680.md) landed transactional SQLite and Postgres storage, but `selfhost.Service` still replayed every stored record into in-memory skip lists on startup and answered every `Top`, `Around`, `Rank`, `Friends`, and operator query from RAM. Two `leaderboardd` processes sharing one Postgres database therefore served diverging boards, startup time and memory grew linearly with entry count, and operator changes (`Hide`, `Unhide`, `DeleteAccount`, `ResetBoard`) did not propagate until restart.

## Decision

Split ranking from persistence behind `selfhost.Ranker` (`Submit`, `Top`, `Around`, `Rank`, `Friends`, `Total`, `DropPeriod`) and implement it in both `selfhost.MemoryRanker` (the existing per-period order-statistic skip list wrapping `MemoryStore` or `FileStore`) and `selfhost/sqlstore.Store` (SQLite and Postgres). `selfhost.New` automatically delegates ranking to `Options.Store` (or `Options.Ranker`) whenever it implements `Ranker`, skipping `Store.Load` at startup and querying SQL directly.

### Schema v4 and SQL ranking strategy

Schema version 4 migrates v1/v2/v3 databases under a transaction lock (`pg_advisory_xact_lock` on Postgres, immediate write transaction on SQLite):

- **Directional covering indexes**: drops legacy `leaderboard_order` and creates `leaderboard_rank_desc(board, period, score DESC, subscore DESC, achieved ASC, account ASC)` and `leaderboard_rank_asc(board, period, score ASC, subscore DESC, achieved ASC, account ASC)`. On Postgres, `account` carries `COLLATE "C"` in both indexes and every inequality/`ORDER BY` clause so tie-breaking matches Go's UTF-8 byte order regardless of the database locale.
- **Trigger-maintained period counts (`leaderboard_period_counts`)**: `AFTER INSERT` and `AFTER DELETE` triggers (`FOR EACH STATEMENT` with transition tables on Postgres; `FOR EACH ROW` on SQLite) keep exact `(board, period)` totals. This reduces `Total`, `Top` total counts, and startup/rotation `Periods` discovery from `O(n)` index scans (~82 ms on 1M rows in pure-Go SQLite) to `O(1)` (~0.24 ms for `Top 100` on 1M rows).
- **Single-statement atomic `Submit`**: `best` uses `INSERT ... ON CONFLICT DO UPDATE ... WHERE` (updating only on strictly better score or equal score with higher `subscore`), `set` unconditionally updates, and `increment`/`decrement` use a single `ON CONFLICT DO UPDATE ... WHERE <bounds> RETURNING score`, eliminating per-record advisory locks while preserving concurrent best scores and increments across processes.
- **Exact rank, keyset `Around`, and disjoint-interval `Friends`**: `Rank` sums four pure index-only range scans (one per tie-break column, avoiding `OR` planner fallbacks); `Around` combines `Rank` with four-bucket keyset neighbor seeks before and after the target; `Friends` sorts found entries in Go and sums disjoint intervals between adjacent friends so the total scan stays bounded by a single pass. Active hidden accounts are fetched once per query via a small join from `leaderboard_hidden` to subtract hidden counts in Go without adding correlated `NOT EXISTS` subqueries to full-board counts.
- **Cross-process operator state**: `Service` reads `leaderboard_hidden`, `leaderboard_resets`, and per-account records through `sqlstore.Store`'s query methods on SQL backends so `Hide`, `Unhide`, `DeleteAccount`, and `ResetBoard` take effect immediately across every replica.

A shared conformance suite (`pkg/online/leaderboard/selfhost/storetest.Run`) verifies identical tie-breaking, operators, pagination, edge-shifted `Around`, `Friends`, `DropPeriod`, hidden visibility, and concurrency across `MemoryRanker`, SQLite, and Postgres, complemented by a two-OS-process Postgres test in `pgstore_test.go`.

## Alternatives considered

- **Computing `Total` with `SELECT COUNT(*)` on every query**: simpler schema without triggers, but benchmarking 1,000,000 entries in `modernc.org/sqlite` showed `COUNT(*)` alone took ~82 ms on every `Top` and `Submit`. `leaderboard_period_counts` brings `Top 100` down to 0.24 ms and top-range `Submit` to 0.84 ms while keeping counts exact even for direct SQL bulk inserts and migrations.
- **A single normalized `rank_score` column instead of two directional indexes**: avoids one extra index per row, but couples stored rows to a board's configured order and breaks `Store.Save` callers that do not call `Configure`. Two directional indexes preserve raw `score` semantics and let any query specify `Board.Order` directly.
- **Using `OFFSET` for `Around` instead of keyset seeks**: simpler SQL, but seeking rank 500,000 of 1,000,000 with `OFFSET` scans and discards half a million rows; four-bucket keyset seeks read only `O(radius)` index entries even when all entries tie on score.

## Consequences

- **Benefits**: Multiple `leaderboardd` processes can now share one Postgres database with immediate cross-process visibility of scores and operator actions, constant startup memory/time regardless of board size, and sub-millisecond `Top` and top-range `Submit` on 1M rows. File and memory stores keep their existing skip-list performance unchanged via `MemoryRanker`.
- **Costs**: Schema v4 adds a second ranking index and `AFTER INSERT`/`AFTER DELETE` count triggers (updating one counter row per newly inserted player; updates to existing players do not touch the counter). Mid-board `Rank` and `Around` on 1M rows still scan the covering index ahead of the player (~80 ms in pure-Go SQLite); applications needing sub-millisecond mid-board ranks at multi-million scale would need an approximate histogram or external order-statistic index.
