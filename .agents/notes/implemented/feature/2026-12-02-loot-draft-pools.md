# Agent Note: Loot draft offer pools and Drafter

Status: implemented

## Problem

`loot.Roller` draws each pick of a drop table independently, so multi-choice progression offers (survivors-like level-ups, roguelite rewards, and auto-battler shops) had to build their own rank tracking, prerequisite gating, mutual exclusions, finite shared stock, rarity curves, banish, lock, reroll, and save-state serialization on top of [`random.Stream.SampleWeighted`](2026-11-29-weighted-sample.md).

## Decision

`pkg/loot` defines a versioned YAML draft pool format (`Pool`, `PoolVersion = 1`, `ParsePool`, `EncodePool`, `ValidatePool`, registered as `loot#pool`) and a stateful `Drafter` (`NewDrafter`) backed by one deterministic `random.Stream`.

### Format and weight contract

- A `Pool` declares `version: 1`, optional `name` and `levelName` (defaulting to `"level"`), an optional `rarityCurve` sorted by strictly increasing `at` thresholds (`at` + `weights` map of rarity name to non-negative float), and `options` with unique `id`, positive `weight`, optional `rarity`, `maxRank`, finite shared `copies`, `requires` (`id` + minimum `rank`), and `excludes`.
- When `rarityCurve` is non-empty, every option must declare a `rarity` present in `rarityCurve`, and the active step is the highest `at <= level` (clamped to the first step below it). Rarity weights are normalized per rarity tier across eligible candidates (`rarityWeight * (rawWeight / raritySum)`), so adding more options to one tier does not dilute rarer tiers.
- When `copies > 0`, effective option weight scales with remaining stock (`weight * float64(remainingCopies)`), so taking a copy makes it proportionally rarer in the shared pool and `Return(id)` restores both stock and relative frequency.
- Weight calculations use only IEEE-754 addition, multiplication and division without fused multiply-add expressions, preserving bit-identical results across amd64 and arm64 under `internal/detmath`.

### Drafter lifecycle and persistence

- `Offer(k)` keeps still-eligible locked choices first (up to `k`) and draws the remaining slots without replacement via `random.Stream.SampleWeighted`, reporting `Offer.Short` when fewer than `k` eligible choices remain.
- `Take(id)` increments rank, decrements finite stock, clears any lock on `id`, removes `id` from the active offer, and prunes any active offer or locked option that became excluded. `Take` does not require `id` to be in the active offer so games can grant starting upgrades or carousel units directly.
- `Reroll()` redraws using the last `Offer`'s requested size while keeping eligible locked choices. `Banish(id)` permanently removes an option for the run. `Return(id)` returns one copy to finite stock (refusing `ErrStockFull` when already at `copies`) and decrements held rank when positive.
- `State()` / `SetState(DrafterState)` snapshot and restore the `random.Stream` state, progression level, held ranks, finite stock, banished and locked lists, active offer and requested offer size as deterministic JSON/YAML-marshalable data. `SetState` validates all fields before mutating, ignores removed option IDs, and defaults newly added finite-copies options to full stock.

## Alternatives considered

### Put draft pools into a new sibling package (`pkg/draft`)

Separating draft pools into a new package would split loot probability systems across two top-level packages and duplicate YAML validation helpers (`validName`, `validWeight`, `MaxWeight`, `MaxCount`) and docs. Keeping `Pool` and `Drafter` in `pkg/loot` preserves existing table APIs untouched while sharing one guide and validation style.

### Multiply option weight directly by rarity weight without per-rarity normalization

Computing `option.Weight * rarityWeight` is simpler, but adding more common options shrinks the effective probability of rare and epic tiers away from the curve the designer authored. Per-rarity normalization honors the authored rarity curve regardless of how many options live in each tier.

### Interpolate rarity curves linearly between thresholds

Linear interpolation between `at` steps would leak non-zero weight to locked rarities before their unlock level and introduce extra floating-point division drift. Step-function lookup matches auto-battler shop odds tables and keeps exact threshold boundaries.

### Reserve finite stock on Offer instead of deducting on Take

Deducting stock as soon as an option is shown in an offer would require tracking reserved-vs-owned stock in save files and explicitly releasing unbought offers on skip. Deducting on `Take` and restoring on `Return` keeps stock accounting leak-free while still preventing duplicates within one offer via sampling without replacement.

## Consequences

- Games get a deterministic, replayable, save-safe progression and shop drafter with strict YAML validation (`*loaderr.Error` field/line diagnostics) and byte-identical round-tripping.
- Because `Drafter` evaluates candidate weights per `Offer(k)` over up to `MaxPoolOptions` (4096) options, offers stay fast and allocation-minimal while immediately reflecting rank, stock, level, ban, lock and exclusion changes.
- `Pool.Options` with `rarityCurve` must assign a declared `rarity` to every option, which catches rarity typos at parse time at the cost of disallowing untiered options in pools that define a curve.
