# Agent Note: Battle rules, states, AI, troop events, rewards, and rpg2d integration

Status: implemented

## Problem

Earlier `pkg/battle` slices delivered only round-based `Resolve`, `Cost` (MP only), basic `State` ticks, and a custom arithmetic formula parser (`2026-11-30-battle-formulas.md`). Issue #1757 also requires ATB gauge mode, full `rpgdata` scopes/formulas/hit/evasion/elements/items/escape, versioned YAML formats for battle rules and status effects, enemy AI, troop events running `pkg/flow.Commands`, victory rewards through `rpgdata.Progression` and `pkg/loot`, and migrating `template/rpg2d` onto `pkg/battle`.

## Decision

`pkg/battle` completes #1757 while preserving the presentation-independent `Runner` and `[]Event` contract introduced in [the initial battle runner note](2026-11-28-rpg-battle-runner.md) and [the battle states note](2026-11-30-battle-states.md), and supersedes the standalone custom parser constraint in [the battle formulas note](2026-11-30-battle-formulas.md) by evaluating formulas with `pkg/expr`:

- **Versioned YAML formats (`RulesVersion = 1`, `StatesVersion = 1`)**: `ParseRules`/`EncodeRules` (`battle-rules.v1.json`) and `ParseStates`/`EncodeStates` (`battle-states.v1.json`) use strict `yaml.v3` decoding (`KnownFields(true)`), reject trailing documents and non-finite or out-of-range numbers with `*loaderr.Error`, normalize empty slices/maps so `Parse(Encode(x))` is lossless, and prepend `# yaml-language-server: $schema=...`.
- **Turn and gauge execution**: `ModeTurn` runs `Resolve` in `(Priority, effectiveAgility, Side, Index)` order; `ModeGauge` advances `Gauge` via `Step(dt)` and executes ready fighters via `Act(cmd)` (ticking only the acting fighter's states and resetting its gauge).
- **Formulas and combat resolution**: `EvaluateFormula` and hit/evasion/crit/escape checks compile expressions with `pkg/expr.ParseVars` over `a.*`, `b.*`, and `party.*`/`troop.*` variables, rejecting `NaN`, `Inf`, and out-of-`int32` results before casting to `int`. `ElementChart` iterates target elements in sorted key order so float64 multiplication is identical across platforms.
- **States, AI, troop events, and rewards**: `StateDef` integrates with `stats.Sheet` and `stats.File`, supports restrictions (`cannot_act`, `attack_enemy`, `attack_anyone`, `attack_ally`), stack scaling, and battle-end/damage-chance removal. `PlanEnemyCommand`/`ResolveParty` select weighted eligible `rpgdata.EnemyAction` entries deterministically on `Runner.RNG`. `CheckTroopEvents` evaluates `rpgdata.TroopEvent` conditions once per turn (or once per battle when `Once` is set) and starts named lists via `FlowCommands.StartList`, one list at a time: `StartList` resets the interpreter, so an event that matches while a list is running or paused on a say or a choice stays unfired and is checked again later instead of cancelling it, and a list that cannot start is reported as `TroopEventFailed` with `Event.Error` rather than silently dropped. `ClaimRewards` sums XP/gold, rolls `LootRoller` or `LootLibrary`, and advances `rpgdata.Progression` + `stats.Sheet` all or nothing: it checks every drop table name before drawing from the stream, and a failed experience award rolls back the members already awarded and the loot stream and pity counters, so a retry never grants XP twice. Escape is a party action: a troop fighter's escape command is refused by `ValidateCommand` and skipped by `Resolve`/`Act`, because `Runner.Escaped` means the party fled.
- **Snapshot (`SnapshotVersion = 1`) and `rpg2d`**: `Snapshot`/`Restore` captures fighters, gauges, `Stats`/`StatBuffs`, `FiredTroopEvents`, `FlowCommands` state, `LootState`, `PartySheets`, `PartyProgressions`, and `RNG`. `template/rpg2d` replaces its custom `battle` struct with `battle.Runner`, keeping its exact combat numbers and playthrough tests intact.

## Alternatives considered

### Keeping a separate custom expression parser for battle formulas

Strongest argument: a tiny 4-operator parser has zero dependency on `pkg/expr` and forbids unknown syntax by construction. Rejected because `pkg/rpgdata` and `pkg/flow` already standardize on `pkg/expr`, which provides deterministic `ParseVars` validation and boolean/numeric evaluation for hit, evasion, crit, and escape formulas as well as damage.

### Embedding `LootRoller` and `FlowCommands` creation inside `battle.New`

Strongest argument: constructing `FlowCommands` and `LootRoller` automatically inside `battle.New` reduces caller wiring. Rejected because games share `flow.Vars`, `CommandRegistry`, and persistent `LootRoller` pity counters across battles; keeping them as optional fields on `Runner` lets `Snapshot`/`Restore` preserve mid-battle command waits and pity counters without owning cross-battle state.

## Consequences

- Games and templates (`rpg2d`) share one deterministic runner covering both round-based and ATB combat without duplicating damage, state, AI, or reward logic.
- Both `battle#rules` and `battle#states` carry published JSON Schemas and conformance tests (`formattest.Run`, `loaderrtest.ExpectField`).
- `battle.EvaluateFormula` now accepts all `pkg/expr` numeric expressions over `a.*` and `b.*` rather than only the 4-operator subset described in `2026-11-30-battle-formulas.md`.
