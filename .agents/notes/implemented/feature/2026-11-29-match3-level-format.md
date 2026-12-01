# Agent Note: Match-3 level format

Status: implemented

## Problem

Match-3 games need a human-readable, diff-friendly, versioned YAML level format supporting irregular board masks with holes, named piece colors, per-column spawners (rows, weights, disabled columns), optional explicit layouts mixed with seeded fills, multi-hit blockers (`jelly`, `ice`, `chain`, `crate`), drop-down exit cells, diverse goals (`score`, `collect`, `clear_jelly`, `bring_down`, `clear_blocker`), and move or time limits—with strict validation, canonical byte-identical round trips, and a published JSON Schema. Issue #1523.

## Decision

`match3.Level` (`FormatVersion = 1`, schema `https://nsgo.games/schemas/match3.v1.json`) defines the canonical YAML format parsed by `ParseLevel` / `LoadLevelFS` and written by `EncodeLevel`:

- **Colors and readable layout tokens**: `colors` declares at least 3 unique non-empty names (forbidding whitespace, `:`, `.`, `?`, `item`, and `special`), assigned 1-based runtime IDs in slice order. Optional `layout` rows use space-separated tokens: `.` (empty or hole), `?` (seeded match-free fill), `item` (bring-down item), `<color>`, `<color>:<special>`, and `special:<special>` (such as `special:color`). Omitting `layout` triggers full seeded playable fill.
- **Mask, spawners, blockers, exits, and goals**: `mask` uses `.` (playable) and `X` (hole) rather than `#` so mask rows stay clear of YAML comment syntax. `blockers` allows at most one `jelly` underlay and one foreground blocker (`ice`, `chain`, `crate`) per playable cell, refusing blockers on holes and refusing pieces inside crates. At least one of `moves` or `timeLimit` (Go duration string via `durationStringTypes`) must be positive, and `goals` requires at least one validated goal.
- **Canonical encoding and conformance**: `EncodeLevel` validates, clones and sorts unordered slices (`spawners` by `column`, `blockers` by `(y, x, kind)`, `exits` by `(y, x)`), normalizes layout spacing, prepends `SchemaComment`, and writes 2-space YAML. `pkg/match3/conformance_test.go` runs `formattest.Run` against `testdata/*.yaml` and `docs/{en,zh}/formats.md` (`<!-- format: match3 -->`), `load_errors_test.go` verifies `*loaderr.Error` field locations, and `tools/gameschema` generates and verifies `website/public/schemas/match3.v1.json`.

## Alternatives considered

1. **Integer cell arrays (`cells: [1, 2, 3, ...]`)**: compact and used in the earlier stub. Rejected because numeric IDs are opaque in diffs, cannot express bring-down items, pre-placed specials, or mixed seeded (`?`) cells cleanly, and force hand-authored full grids even for seeded levels.
2. **Using `#` for holes in `mask`**: visually familiar from ASCII dungeon maps. Rejected because `#` starts a YAML comment when preceded by whitespace or at the start of an unquoted token, forcing noisy quoting; `X` and `.` stay clean and unambiguous (only all-dot rows like `'......'` are quoted by `yaml.v3` due to the `...` YAML document-end rule).
3. **Separate top-level lists for `jelly` and `blockers`**: mirrors the runtime `Cell.Jelly` vs `Cell.Blocker` split. Rejected because authors think of jelly, ice, chain, and crate uniformly as cell blockers with hit points; one sorted `blockers` list with a validation rule allowing one `jelly` plus one foreground blocker per cell is shorter to author and diff.

## Consequences

- **Benefits**: Levels are plain-text YAML that humans and AI tools can read, edit, validate via `match3.v1.json`, and round-trip byte-identically. `pkg/match3` is removed from `internal/repocheck/conformance_test.go`'s `notFormats` exemptions and checked by full format conformance and `gameschema -check`.
- **Costs**: Upgrading the experimental `Level` struct from flat `goal`/`cells` to structured `colors`/`goals`/`mask`/`layout`/`spawners`/`blockers` breaks any consumer of the pre-#1523 prototype (none existed outside `pkg/match3` tests), documented in `changelog.d/1523-puzzle-match3.md`.
- **Verification**: `TestFormatConformance`, `TestParseLevelLoadErrors`, `TestParseAndEncodeLevelRoundTrip`, `TestMatch3SchemaShapeAndValidation`, `go run ./tools/gameschema -check`, and `go tool nsgo test ./internal/repocheck`.
