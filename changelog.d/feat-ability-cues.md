### Added

- `game/pkg/ability`: version 2 abilities can declare `cues` (dotted gameplay cue tags such as `cue.hit.fire`), with `Caster.Cues`, `Caster.CueEvents` and `Caster.ActiveCues` for deterministic cue dispatch and rollback reconciliation (#1722).
- `game/pkg/stats`: version 2 effects can declare `cue` (such as `cue.status.burning`), emitted on `EffectEvent.Cue` / `EffectEvent.CueEvents`, reported on `ActiveEffect.Cue` and tracked by `Sheet.ActiveCues` across snapshots and rollbacks (#1722).
- `game/pkg/cues`: published `https://nsgo.games/schemas/cues.v1.json` (`cues.SchemaURL`) and added `Player.DispatchAll`, `Player.IsActive` and `Player.Active` while keeping `pkg/cues` free of NSGo, rendering and audio dependencies (#1722).
- `game/pkg/cues/cuefx`: client-side cue presentation `Runner` with `WatchCaster` and `WatchSheet` subscriptions, pooled `particles.Emitter` management, looping sound start/stop tracking, deterministic `ShakeOffset`, target `FlashState`, animation callbacks and rollback `Reconcile` (#1722).
- `game/pkg/tooling/assetcheck` and `game/pkg/tooling/refs`: `game check` validates `cues.yaml` / `*.cues.yaml` syntax, cue tags across cues, abilities and stats against `tags.yaml`, and referenced particle and sound asset paths; `refs.PlanRenameTag` renames `effect.cue` and `ability.cues` tags across files (#1722).
- `examples/hitstop`: end-to-end live canvas and `assetcheck` test exercising version 2 ability/stats cues, hit sparks, camera shake, sprite flash and active status particle auras through `cuefx.Runner` (#1722).
