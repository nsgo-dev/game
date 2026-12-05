# Agent Note: Physics puzzle template with a slingshot, breakable blocks and joints

Status: implemented

## Problem

`pkg/physics` held a deterministic rigid-body solver with joints that break, contact events with approach speeds and swept bullets (see `docs/en/physics2d-rigid.md`), but no template showed a game built on it: levels of stacked bodies loaded from data, a launch aimed by drag, keys and a controller, breaking by impact, a win or loss decided only once the world has come to rest, and a bot that proves every level can be won (#3353).

## Decision

The `template/physics2d` module is Topple Yard. `Sim` in `sim.go` owns a level's `physics.RigidWorld` and knows nothing of the screen, so the game, the tests and the playtest bot play the same level the same way.

- **Data**: `physics.yaml` holds the stage (world units of a 1600×900 stage the view scales to fit), gravity, step rate and substeps, the slingshot, the projectile and the materials (density, friction, restitution, break speed, points). `levels.yaml` holds packs and levels of boxes, wedges and balls with optional distance and revolute joints and break forces. Both are strict (`KnownFields`, one document) and canonical (`TestDataFilesAreCanonical`); levels are checked against the materials.
- **Aims are whole numbers** (degrees and percent), so a drag, the stick and the keys that give the same numbers launch the same shot, and the bot's moves are aims (`a35p80`).
- **Breaking**: a piece breaks on a `ContactBegin` whose `ApproachSpeed` reaches its material's `BreakSpeed`; joints snap through `BreakForce` and `JointBreakEvents`; a body past the stage's sides or bottom is removed. Fixed bodies never break.
- **Rest**: a shot ends when every moving body sleeps, or when every one stays under the sleep thresholds for `DefaultTimeToSleep`, or after `settleSteps`. The calm rule exists because a body hanging from a joint under load never sleeps (the solver keeps correcting the joint's stretch). The next launch and a loss wait for rest; `TestEveryShotOfTheBotsWinsSettles` and the playtest's `settle_steps` metric keep every winning shot under the bound.
- **The projectile is a `Bullet` only in flight**: after its first contact `strike` clears `Bullet` and adds damping, as a bullet resting against other bodies kept gaining speed from gravity and never slept.
- **Balls get linear and angular damping**, standing in for rolling resistance the solver does not model, so a knocked target stops rather than creeping.
- **Playtest**: the `puzzle-solver` bot runs `SolvePuzzleBFS` over 15 aims per launch (`botAims`), with a cache of replayed shots, and reports `winnable`, `par_reachable` and `settle_steps`; `brief.yaml` holds the targets the last two cite.
- The template pins the same `game` pseudo-version as `merge2d`, with `game.yaml` version 2.

## Alternatives considered

### Continuous aims

Float angles and powers would let a drag aim more finely, but the bot could not enumerate them and a replay recorded from a drag could not be reproduced by keys. Whole-number aims cost nothing visible at the slingshot's scale.

### Wait only for sleep

Waiting until `RigidWorld` reports every body asleep is simplest, but levels with ropes and hinges under load would hold each shot until `settleSteps`. The calm rule uses the same thresholds as sleep.

### A `Bullet` for the whole shot

Keeping `Bullet` on after impact matches the field's description, but led to a projectile that never came to rest on a stack; the sweep only matters while it moves fast enough to pass through a thin block.

## Consequences

The repository has a physics puzzle to copy or initialize as `github.com/nsgo-dev/game/template/physics2d`. Pieces are procedural shapes with no sound, so a production game supplies art and audio. The bullet-at-rest and jointed-bodies-never-sleep workarounds stay in the template until the solver handles them. Verification: `go tool nsgo test ./template/physics2d/template` plays wins and losses by touch, the mouse, a controller and the keyboard, snaps a rope, replays a shot to the same checksum, and runs the playtest bot over every level.
