# Agent Note: Merge-game chains, generators, orders and board state

Status: implemented

## Problem

A merge game (issue #1527) is mostly data and rules: chains of tiers that two equal items merge up, generators that drop weighted items for energy and a charge that recharges while the game is closed, orders that take items for coins and XP, and a board with locked regions, sell and undo, saved after every move. No package held those rules, and the `merge2d` template needs them before it can draw anything.

## Decision

`pkg/mergegame` owns four version-one YAML formats and the board rules, and draws nothing.

- **Formats**: chains (`Parse`, `Encode`), generators (`ParseGenerators`), orders (`ParseOrders`) and board state (`ParseBoard`, `EncodeBoard`), each with a `*Version` constant and an entry on `docs/{en,zh}/formats.md` (`mergegame`, `mergegame#generators`, `mergegame#orders`, `mergegame#board`) checked by `formattest.Run`. Each refuses unknown fields, trailing documents and bad values with a `*loaderr.Error` naming the field. Items are a chain ID and a tier ID inline (`chain`, `tier`), so every document reads the same way.
- **Cross-document checks are separate**: `Generators.Check`, `Orders.Check` and `BoardState.Check` take the chains, so each format still parses alone (the conformance checks and a save slot need that) and a missing tier fails at load with its field path, wrapping `ErrUnknownItem`.
- **Board rules**: `Board.Move` is a drag: onto empty it moves, onto an equal item below the chain's last tier it merges on the target, onto anything else it swaps; two top-tier items swap. Locked cells hold no item and take none. `Sell` keeps exactly one sale for `UndoSell`, which returns the item to its cell or the nearest free cell. `Fill` is all-or-nothing and takes cells row-major. `FreeCellNear` breaks distance ties by row then column, so a board always drops into the same cell.
- **Time lives in `idle.Meter`**: energy and each generator's charges are `idle.Meter`s (`Generator.Meter`), so they refill offline with `idle`'s rewind protection. `Board.Tap` checks the generator, a free cell, energy and a charge before spending anything, then picks an output with `random.Stream.WeightedIndex`, so a refused tap spends nothing and a seeded stream gives the same drops.
- **Board state**: `Board.State` lists locked cells and items row-major plus the pending sale, so the same board saves the same bytes; meters and the random stream save beside it through their own `State` methods.

## Alternatives considered

1. **Reuse `loot` tables for generator outputs**: `loot` already has weighted entries, pity and nested tables. Rejected because a generator also needs energy, charges and recharge, its outputs must be chain tiers the chains check, and pity and nested tables have no meaning for a merge drop; one more format keeps a generator in one place.
2. **Reuse `placement.Grid` or `cards.Board` for the board**: both have occupancy and drag rules. Rejected because neither knows tiers, merge-or-swap, sale undo or a saved form, and `placement` (#1521) is built around multi-cell footprints, which merge items do not have; the board is a flat slice of items.
3. **Let the board own energy and charges**: one `Tap(cell, now)` call would be simpler. Rejected because the game saves, displays and grants energy (rewarded ads, level-ups) outside the board, and `idle.Meter` already solves offline refill and clock rewinds.
4. **Keep the data inside the template**: rejected because other merge games and tools would re-implement validation and round trips.

## Consequences

- The `merge2d` template builds on the package for its view, input, progression and saves (`2026-12-04-merge2d-template-1527.md`); the template itself, a hold area, level curves and region unlock data, liveops hooks and cloud save are not part of the package.
- `Document.Validate` now returns `*loaderr.Error` values with a field path and fix, so its messages gained those parts.
- Only the last sale is undoable, and it stays undoable across later moves until the next sale or undo, and it is saved with the board.
- Verification: `go tool nsgo test ./pkg/mergegame/... ./internal/repocheck` covers the formats' conformance, the page examples, the board rules, refusals that spend nothing, deterministic taps and an energy run-out restored across a simulated absence.
