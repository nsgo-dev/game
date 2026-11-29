# Agent Note: Deterministic gameplay cue boundary

Status: implemented

## Problem

Ability and effect state needs a presentation mapping without importing rendering or audio code into deterministic gameplay and headless server builds (#1722). Rollback replay also needs one-shot cues to avoid duplicate flashes and sounds, while active cues must follow the corrected gameplay state without restarting a loop that never stopped.

## Decision

`pkg/cues` owns a strict version 1 YAML mapping from dotted tags to presentation descriptions (`particles`, `sound`, `shake`, `flash`, `animation`), listed on the File Formats page as `cues` and checked by `formattest` and `loaderrtest`. Validation errors are `*loaderr.Error` values naming the field. A cue must set `once`, `whileActive` or both and name at least one handler, so a misspelled or empty cue cannot silently do nothing.

`Player` dispatches events through injected `Hooks`. `once` makes a cue react to `EventExecuted`, deduplicated by tag, target, instance and simulation step; `whileActive` makes it react to `EventAdded` and `EventRemoved`, tracked by tag and target, with `EventAdded` ignored while the cue is already active. The two event families never share bookkeeping: an earlier draft deduplicated a combined cue's `EventAdded` by its one-shot key, so a cue stopped by a rollback and re-added on the same step never restarted. `Reconcile` is called once after re-simulation with the corrected present state, stops missing cues in tag and target order (not Go map order) and starts new ones in input order, so a cue active on both sides of a rollback keeps playing. `Forget(before)` bounds the one-shot records to the rollback window. The package imports only YAML and the repository's loader helpers.

## Alternatives considered

- Put particle and sound implementations directly in `pkg/cues`. This would make the mapping convenient for one client, but it would pull platform media code into headless builds and make tests non-deterministic.
- Make one-shot suppression wall-clock based. Simulation step and event identity are stable across replay and rollback, while wall-clock timestamps are not.
- Reconcile against the restored past state before re-simulation. It stops a loop at the rollback point and restarts it when the replay re-adds it, which doubles the start the issue's acceptance forbids.
- Put the format in `pkg/ability` as `ability.CuesDoc` (a parallel draft, #2177). Effects in `pkg/stats` also fire cues, and a cue file has its own player, so the format got its own package instead of growing `ability`.

## Consequences

Cue files can be checked, reviewed and round-tripped independently of a game. Clients must provide hooks, decide how assets attach to targets, and call `Forget` as their rollback window advances. Tags and file paths are only checked for shape: the shared tag registry (#1720), effect cue fields (#1721) and sound files (#1401) are open, and `game check` validation of tags and asset paths, ability and effect files naming cues, and subscription to `ability.Caster` and `stats.Sheet` events remain follow-up work that can tighten checks without changing the dispatch contract.
