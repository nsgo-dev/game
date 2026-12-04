# Agent Note: survivors2d template

Status: implemented

## Problem

Issue #1525 asks for a survivors-like template: the genre stresses what a 2D engine must get right on a phone (a thousand and more moving sprites, no allocations per step, a frame-time budget), so the template doubles as the benchmark that proves it. No template combined the [spawn director](../../implemented/architecture/2026-11-29-spawn-director-1516.md), the [loot draft pools](2026-12-02-loot-draft-pools.md), `spatial.Hash`, `mempool` and `entities` LOD in one game held to zero allocations at 1500 enemies.

## Decision

`template/survivors2d` is its own module, embedded at `internal/gamecli/_templates/projects/survivors2d` and registered in `internal/gamecli/templates.go`, built like [shmup2d](2026-11-25-shmup2d-template.md): a pure `world` stepped with one step's `controls` and reporting an `events` bitset, a painter, native HUD and menus, and `nsgotest` playthroughs.

### Data contracts

- `data/stage.yaml` (`stageFile` in `formats.go`) holds the hero, the experience curve (`xp.first + xp.step*(level-1)`), the gem cap and a `spawn.Document`; `data/enemies.yaml` and `data/weapons.yaml` are the template's own versioned formats; `data/upgrades.yaml` is a `loot.Pool` and `data/patterns.yaml` a `bullets.File`. Every format refuses unknown fields and must be byte-equal to its encoder's output (`TestDataFilesAreCanonical`, `-update` rewrites them).
- `gameData.check` (`data.go`) refuses files that disagree: a spawned enemy that does not exist, no boss, a pool option whose `maxRank` differs from its weapon's or passive's rank count, a weapon or passive missing from the pool, an evolution that does not require its base at its last rank, or a bolt pattern or frame that does not exist.

### Step contracts

- A step never allocates once the run has started: `newWorld` prewarms the enemy pool to `maxEnemies` and grows the `spatial.Hash` buckets and maps through `primeIndex`, events are a bitset, and every buffer is sized up front. `TestLateGameStepAllocatesNothing` holds 1500 enemies with every weapon at its last rank to zero allocations.
- Separation runs once per step through `spatial.Hash.QueryPairs` after the index is rebuilt, pushing both enemies of an overlapping pair apart and skipping pairs where neither is on screen; querying the hash per enemy cost about three times as much.
- Enemies off screen step every second or fourth step through `entities.ResolveLOD`, accumulating their elapsed time, and a minion left beyond `relocateDistance` is moved back onto the spawn ring.
- The full-rate band is sized from what a window can show, not from the spawn square: `screenReach` (440 points) is the half-diagonal of a 360 by 800 view, which covers an upright phone up to 20:9 (an iPhone's 390 by 844 window shows 360 by 779, whose corners are about 430 points away) and 16:9 to 20:9 landscape windows. The first band ends at `screenReach / (1 - lodHysteresis)` with a hysteresis of 0.05, so an enemy walking in from the spawn ring (about 491 points out) is back at full rate and kept apart from the others before it comes into view. An earlier band of `arenaHalf + 40` with a hysteresis of 0.1 left enemies between about 333 and 390 points above or below the hero on an upright phone moving every second step and overlapping; `TestEnemiesInViewMoveEveryStep` checks the band against `viewport.Layout` for those windows. The change moves the horde enough that the controller playthrough's fifth level-up, which fell just before two minutes, came after it, so the controller now plays the opening three minutes, which hold six level-ups against the five the test requires.
- When the ground holds `gems.max`, the gem farthest from the hero merges into each new drop. Merging into the last gem dropped let experience pile up out of reach whenever the hero walked away, and a run's level could stall near 9 while the bot killed thousands.
- `TestLateGameStepFitsTheBudget` takes the fastest of 15 batches of 20 steps and fails above 4 ms, a quarter of a 60 Hz frame on a phone that runs the simulation about four times slower than a CI runner; it skips in `-short` mode and under the race detector.

## Alternatives considered

1. **The level-up screen in `gameui`**, as the issue suggests: `gameui` draws widgets into the canvas, while the other templates' menus and HUDs are native NSGo views over it, which carry accessibility, focus and touch handling for free. The template keeps native views so a level-up card is a `base.Button` like every other menu item.
2. **One `pushApart` query per enemy on screen**: simpler to read, but it dominated the step at 1500 enemies (about 3.4 ms against about 1 ms for `QueryPairs` on the same machine).
3. **A 1 ms budget**: the step fits it on an idle machine, but shared CI runners under load measured 1.5 to 4.5 ms, so the test would fail for reasons that are not the template's.

## Consequences

- **Benefits**: the template is a playable, tested survivors-like and a regression benchmark for `spawn`, `loot`, `spatial`, `mempool`, `entities` and `bullets` together; three bot runs with different drift, a controller playthrough and the determinism check guard its balance and its step.
- **Costs**: the controller playthrough draws the opening three minutes and the last half minute before the boss through `nsgotest` and plays the middle on the world directly, still about a minute and a half of CI time, and the three bot runs about a minute more; the time budget is a coarse bound rather than a measurement on a real phone.
- **Audit of existing notes**: [spawn director](../../implemented/architecture/2026-11-29-spawn-director-1516.md), [spawn step limit](../../implemented/bug-fix/2026-11-30-spawn-step-limit-2638.md) and [loot draft pools](2026-12-02-loot-draft-pools.md) describe the packages this template uses and remain accurate; [shmup2d](2026-11-25-shmup2d-template.md) is unrelated beyond the shared layout.
