# Agent Note: Ability gameplay effects

Status: implemented

## Problem

`pkg/ability` previously handled costs, cooldowns, charges, cast/channel timers and string conditions, then emitted `EventActivated` and left games to implement damage, healing, buffs, debuffs, periodic ticks, stacking, tag grants and immunity manually. `pkg/stats` only applied flat modifier lists with an optional step duration and ignored its `kind`, `period`, `grantTags` and `immuneTo` metadata. Rebuilding effect rules in `OnEvent` callbacks invited non-deterministic wall-clock timers, RNG drift on refused applications and broken `Snapshot`/`Restore` rollback state.

## Decision

`pkg/stats` and `pkg/ability` both move to `CurrentVersion = 2` (retaining `MinVersion = 1` with lossless round-trip support for version 1 files) to execute deterministic, step-counted gameplay effects integrated with [gameplay tags](2026-11-30-gameplay-tags-1720.md) and [gameplay cues](2026-11-28-ability-cues.md).

### Format versions and compatibility

- **`pkg/stats` (`MinVersion = 1`, `CurrentVersion = 2`)**:
  - Version 1 files continue to decode and encode through an internal `v1File`/`v1Effect` wire representation so flat `immuneTo: [tag]` lists and v1 key order round-trip byte-for-byte; version 1 refuses v2-only fields (`tickOnApply`, `chance`, `tags`, `require`, `ongoing`, `stacking`, query-map `immuneTo`).
  - Version 2 `Effect` adds `kind: instant | timed | infinite`, `steps`, `period`, `tickOnApply`, `chance` (`[0, 1]`), `tags`, `grantTags`, `require`, `ongoing`, `immuneTo` (all strict `*tags.QueryDoc` mappings, non-empty when set), and `stacking: {limit, by: target|source, onReapply: refresh|extend|keep|separate, period: keep|reset, onExpire: all|one}`.
  - Instant effects forbid persistent-only fields (`steps > 0`, `period > 0`, `grantTags`, `ongoing`, `immuneTo`, `stacking`). Pure tag-granting, immunity, or hook-driven v2 effects may omit `modifiers`.
- **`pkg/ability` (`MinVersion = 1`, `CurrentVersion = 2`)**:
  - Version 1 keeps string `conditions` and refuses v2 fields (`tags`, `requires`, `blockedBy`, `cancels`, `effects`).
  - Version 2 refuses string `conditions` and adds `tags`, `requires`, `blockedBy`, `cancels` (`*tags.QueryDoc`) and `effects: [{effect, to: self|target}]`.
- `pkg/tooling/assetcheck` and `pkg/tooling/refs` validate and rename gameplay tags across both v1 and v2 stats files and v2 ability sets.

### Application order, stacking and per-step execution

- **`Sheet.Apply(source, effect)`** returns `(EffectHandle, error)` and evaluates checks in a fixed order: structural validation, active non-suppressed `immuneTo` queries (against incoming `tags ∪ grantTags`), `require` query (checked once on apply), stacking capacity (`limit`), and finally `chance` rolled from `Sheet.Random` (`*random.Stream`). Any refusal by immunity, `require`, or stack limit emits `EventEffectRefused`, returns `(0, nil)`, and **never** draws from `Sheet.Random`.
- **Instant effects and periodic ticks** modify stat base values directly (clamped to the stat's `Min`/`Max` when defined), while non-periodic timed and infinite effects attach modifiers scaled by stack count (`add` multiplies by `stacks`, `mul` raises via deterministic integer multiplication `powFloat`, `override` stays constant) so removal restores the stat exactly.
- **`Sheet.Step()`** executes in one fixed order every step:
  1. **Expire**: decrement `remaining` on timed standalone modifiers and timed effects. If a non-suppressed periodic effect reaches `remaining == 0` on the same step its period reaches 0 (and its `ongoing` query holds), the final tick fires before expiry so a 300-step poison with a 60-step period deals exactly 5 ticks. Under `onExpire: one` with `stacks > 1`, one stack drops and `remaining` resets to `Steps`; otherwise the effect is removed and its modifiers and `grantTags` detach.
  2. **Evaluate `ongoing`**: suppress active effects whose `ongoing` query became false (detaching modifiers, removing `grantTags` and immunity, holding the period while duration keeps counting down) and resume suppressed effects whose `ongoing` query became true, resetting `periodLeft = Period` and skipping Phase 3 on the resume step so the next tick is a full period away and toggling a requirement cannot farm ticks.
  3. **Tick periods**: advance remaining active non-suppressed periodic effects and apply scaled modifiers to stat base values.
  4. **Recompute**: flush dirty stats in definition order (`OnChange`) and deliver queued `EffectHook` (keyed by effect name) and `OnEffect` events.
- **Snapshots and rollback cues**: `Sheet.Snapshot`/`Restore` serialize bases, standalone modifiers, active effects (handles, sources, definitions, stacks, remaining steps, period timers, tick counts, suppression, attached modifier IDs), explicit tags, monotonic counters and `Sheet.Random` state. Every applied effect (including instant effects) receives a monotonic `EffectHandle`, and `EffectEvent.CueEvents(target)` keys one-shot cues by `(handle, step)` (plus tick index for periodic ticks) so rollback re-simulation does not replay hit flashes; `Sheet.ActiveCues(target)` feeds `cues.Player.Reconcile`.
- **`ability.Caster`**: `TryActivateOn(id, target)` binds a target `*stats.Sheet` (remembered across cast time until completion) and applies declared `effects` using `Caster.Source` (or `"ability:" + id`) so `stacking: {by: source}` separates stacks per caster. `blockedBy` returns `ReasonBlocked` (and interrupts active casts/channels with `ReasonBlocked`), while `cancels` matches an active ability's `tags` to cancel it unless `blockedBy` matches caster tags or the active ability's tags. Query evaluation on `Caster.Update` performs zero heap allocations.

## Alternatives considered

- **Keep `Sheet.Apply` returning `([]ID, error)` and add a separate `ApplyEffect` method**: avoids breaking the experimental `Apply` signature. Rejected because #1721 specifies `stats.Sheet.Apply` returning an effect handle, and splitting two parallel apply paths on `Sheet` leaves callers confused about which method enforces stacking, tags, immunity and periodic ticks.
- **Require a `*tags.Registry` on every `Sheet` and `Caster`**: lets every query compile up front to integer interval checks. Rejected as a hard requirement because standalone sheets and unit tests often do not build a project tag registry; instead `Sheet` mirrors into an optional `Sheet.Tags` (`*tags.Container`) when provided and falls back to zero-allocation hierarchical `internal/tagmatch` string matching when nil.
- **Use `math.Pow` for multiplicative stack scaling**: shorter than integer exponentiation. Rejected because `math.Pow` can differ by 1 ULP across platforms and libc versions; binary exponentiation with IEEE 754 multiplication is O(log stacks) and bit-identical across architectures.
- **Modify `template/rpg2d` or `template/action3d` in the same PR**: satisfies the template usage note immediately. Rejected because CI tests every `template/*/template` module against the older `github.com/nsgo-dev/game` revision pinned in its `go.mod.tmpl` (`GOWORK=off`), so referencing v2 formats or new symbols in a template before this PR merges and `go.mod.tmpl` is bumped breaks template CI; adopting v2 periodic/stacking effects in templates is deferred to a follow-up PR after the module pin advances.

## Consequences

- **Benefits**: Instant, timed and periodic gameplay effects, stacking, suppression, immunity, chance rolls and ability tag interactions are fully data-driven, step-deterministic, zero-allocation on `Caster.Update`, and round-trip cleanly through `Snapshot`/`Restore` and rollback cue deduplication. Existing version 1 `stats` and `ability` YAML files continue loading unchanged.
- **Costs**: Experimental API signatures in `pkg/stats` (`Apply`/`Refresh` return `(EffectHandle, error)`, `Effect.Kind` is `EffectKind`, `Effect.ImmuneTo` is `*tags.QueryDoc`) changed and require the `### Changed` changelog entries; updating `template/rpg2d` or `template/action3d` to use v2 periodic and stacking effects waits on a follow-up PR after `go.mod.tmpl` pins this commit.
- **Verification**: `go tool nsgo check` on `pkg/stats`, `pkg/ability`, `pkg/tooling/assetcheck`, `pkg/tooling/refs`; `GOFLAGS=-race go tool nsgo test` across `pkg/stats`, `pkg/ability`, `pkg/tags`, `pkg/cues`, `pkg/save/savetest`, `pkg/tooling/assetcheck`, `pkg/tooling/refs`; `go tool nsgo test ./internal/repocheck`; `go run ./tools/changelog check`; and `bun run verify-notes`.
