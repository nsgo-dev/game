# Agent Note: Match-3 board core

Status: implemented

## Problem

Match-3 games share a deep set of deterministic rules—shape classification (`line3`, `line4`, `line5`, `L`, `T`), special creation and swap combinations, special-triggering-special chain reactions, multi-hit blockers (`jelly`, `ice`, `chain`, `crate`), gravity across holes and past fixed blockers, score-ranked hints, deadlock reshuffles that leave blockers intact, saveable RNG state, and headless level difficulty testing—that are easy to get subtly wrong when re-implemented inside each game (as `examples/slidegem` previously did in a private 6×6 `board.go`). Issue #1523.

## Decision

`pkg/match3.Board` runs deterministic match-3 boards from a validated `Level` (see [Match-3 level format](2026-11-29-match3-level-format.md)) and a `*random.Stream`:

- **Step-by-step `Resolution`**: `Board.Swap(a, b)` resolves the entire turn deterministically and returns a `Resolution` whose ordered `Steps` record `Combo`, `Matches` (with `Shape`, `Orientation`, `Origin`), `SpecialsCreated`, `SpecialsTriggered`, `Cleared`, `BlockerDamage`, `ItemsCollected`, `Falls`, `Spawns`, and `Score`. Views (including `examples/slidegem`) animate one step at a time with `tween` and `particles` without duplicating board rules.
- **Shape detection & `RuleSet`**: `FindMatches` merges intersecting same-color runs into connected components and classifies `line3`, `line4`, `line5`, `L` (corner endpoint intersection), and `T` (non-corner or cross intersection). `RuleSet` (defaulting to `DefaultRules()`) lets games register creation rules, trigger effects, order-independent special-swap combinations, and scoring formulas. Chain reactions resolve in deterministic BFS queue order with a per-step `triggered` guard and protect specials created in the same step from self-destruction.
- **Blockers & gravity**: `Cell` separates underlay `Jelly` HP from one foreground `Blocker` (`ice`, `chain`, `crate`), allowing jelly beneath any foreground blocker. Gravity loops deterministic vertical compaction (passing over masked holes and stopping at foreground blockers), per-column spawner refills, and left-then-right diagonal slides under fixed blockers, tracking each piece's original coordinate so every moved piece emits a single net `Fall` or `Spawn`.
- **Hints, reshuffles, snapshots, and headless testing**: `ValidMoves` / `Hint` rank legal swaps by descending immediate step-1 score without advancing `rng`; `Reshuffle` preserves holes, blockers, immovable pieces, and bring-down items while guaranteeing no immediate matches and at least one valid move whenever geometry permits; `Snapshot` / `Restore` capture `random.State` for bit-identical continuation; `Simulate` and `Solve` provide deterministic headless difficulty testing and bounded BFS/beam solving without importing `pkg/tooling/playtest`.

## Alternatives considered

1. **Incremental mutation methods (`FindMatches`, `ClearMatches`, `ApplyGravity`) driven by the view**: matches SlideGem's original private `board.go` and lets the view interleave animations directly with board mutations. Rejected because special chains, exit-item re-drops, and multi-pass diagonal gravity require tightly coupled invariant handling inside the engine, and headless bots/simulators need one atomic `Swap` call returning a complete deterministic `Resolution`.
2. **Hard-coding specials instead of a `RuleSet` registry**: simpler switch statements for line, area, and color specials. Rejected because match-3 games routinely customize special creation shapes, blast footprints (such as diagonal blasts or propeller missiles), combinations, and scoring formulas; a cloned `RuleSet` gives sensible defaults via `DefaultRules()` while allowing per-board overrides with no global mutable state.
3. **Importing `pkg/tooling/playtest` directly from `pkg/match3`**: would expose a pre-built `playtest.PuzzleState` wrapper inside `pkg/match3`. Rejected because `pkg/match3` is a release-linked runtime package while `pkg/tooling/playtest` is dev-time tooling (see [Repository layout](../../implemented/architecture/2026-11-27-repository-layout-2.md)); exposing `StateKey()`, `GoalProgress()`, `Won()`, `Lost()`, `ValidMoves()`, and `Clone()` lets tests and tooling adapt `*Board` to `playtest.PuzzleState` in ~20 lines.

## Consequences

- **Benefits**: `examples/slidegem` and future puzzle games share one deterministic, race-tested match-3 engine with full shape/special/blocker/gravity semantics, exact replay/save continuity via `Snapshot`/`Restore`, and headless `Simulate`/`Solve` level tuning.
- **Costs**: `pkg/match3` is experimental and its API changed from the earlier flat `[]int` prototype (`New`, `At`, `Matches`, boolean `Swap`) to `NewBoard` and `Resolution`-returning `Swap`, recorded under `Changed` in `changelog.d/1523-puzzle-match3.md`.
- **Verification**: `go tool nsgo check ./pkg/match3`, `GOFLAGS=-race go tool nsgo test ./pkg/match3`, `examples/slidegem` tests under `-race`, and `go tool nsgo test ./internal/repocheck`.
