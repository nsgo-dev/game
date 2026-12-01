### Added

- `game/pkg/match3`: added full deterministic match-3 level and board simulation: versioned YAML levels (`Level`, `ParseLevel`, `LoadLevelFS`, `EncodeLevel`, JSON Schema `match3.v1.json`) with masks/holes, named colors, weighted/positioned/disabled column spawners, initial layouts or seeded playable fill, multi-HP blockers (`jelly`, `ice`, `chain`, `crate`), exit cells, goals (`score`, `collect`, `clear_jelly`, `bring_down`, `clear_blocker`), and move or time limits; `Board.Swap` returning step-by-step `Resolution` waves; shape detection (`line3`, `line4`, `line5`, `L`, `T`); extensible `RuleSet` with default line, area, and color-clear specials and swap combinations; score-ranked `Hint()` / `ValidMoves()`, `Dead()`, and seeded `Reshuffle()` preserving blockers; `Snapshot` / `Restore` capturing `random.State`; and headless `Simulate` / `Solve` helpers compatible with `pkg/tooling/playtest` (#1523).

### Changed

- `game/pkg/match3`: evolved the experimental `Board` and `Level` API from the initial flat-grid prototype (`New`, `At`, `Matches`, boolean `Swap`, and flat `Cells` level) to `NewBoard` backed by `random.Stream`, step-by-step `Resolution`-returning `Swap`, `FindMatches` with shape classification, and the full version 1 YAML `Level` schema (#1523).
- `examples/slidegem`: migrated the SlideGem puzzle board onto `pkg/match3` with an embedded canonical `level.yaml` and step-by-step `Resolution` cascade animation (#1523).
