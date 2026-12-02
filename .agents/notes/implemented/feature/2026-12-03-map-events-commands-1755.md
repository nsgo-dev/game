# Agent Note: Resumable command interpreter and map_event scene component

Status: implemented

## Problem

The initial [YAML map-event format](2026-11-28-flow-map-events.md) delivered version 1 pages with `say`, `wait`, `set` (integer-only), and `self` backed by private runner maps because `flow.Vars` (#1754), `pkg/expr` (#1364), and `tile_movement` (#1752) were not yet on `main`. Authors still lacked `choose`, `if`/`else` expressions, `flow.Vars` integration, `give`/`take`, `move` routes, `transfer`, `sound`, nested `run` lists, game-registered `call` commands with load-time parameter checks, bidirectional Yarn dialogue integration, and a built-in `map_event` scene component with `action`/`touch`/`autorun`/`parallel` triggers.

## Decision

Extend `pkg/flow` compatibly (preserving the stable `flow` API surface) with `flow.Commands` and `flow.CommandRegistry`, wire `pkg/dialogue` bidirectionally, and implement the built-in `map_event` scene component in `pkg/sceneformat` using `tile_movement` for movement routes:

- **Resumable command interpreter (`pkg/flow/commands.go`, `pkg/flow/events.go`)**: `flow.Commands` executes `EventCommand` slices (`say`, `choose`, `if`/`else`, `wait`, `set`, `self`, `give`, `take`, `move`, `transfer`, `sound`, `run`, `call`) without blocking the loop. Interactive `say` (`OnSay` returning `false`), `choose`, `wait`, `move` (`wait: true` returning a `flow.Step`), `run.dialogue`, and async `call` commands pause cleanly and resume on later `Update(dt)` / `Continue()` / `Choose(index)` calls. `CommandsSnapshot` captures the full nested `root`/`list`/`then`/`else`/`choice` frame stack, wait state, and pending choice indices for YAML/JSON save slots, and `EventRunner` delegates to `Commands` while preserving every existing exported `EventRunner` and `EventSnapshot` signature.
- **Conditions, `Vars`, `expr`, and registered commands**: `EventConditions` adds `items` and `expr` (`pkg/expr` boolean conditions with built-in `self(key)`, `has_item(id)`, and `item_count(id)` functions); `SetCommand` accepts `bool`/`int`/`float`/`string` literals or `expr` via custom `MarshalYAML`/`UnmarshalYAML` while keeping `Value int` intact for `apidiff`; `EventRunner` / `Commands` read and write shared `*flow.Vars` and `Vars.Self(objectID)` when attached. `CommandRegistry` validates `call` command names, required args, unknown args, parameter kinds, `[Min, Max]` bounds, and `Enum` values at load time (`ParseMapEventWith`, `ParseCommandsWith`).
- **Bidirectional Yarn integration (`pkg/dialogue/dialogue.go`)**: `dialogue.Options.Commands` and `Options.CommandLists` run `<<run list>>` and `<<call name key=val...>>` from Yarn scripts (pausing in `StepWaiting` until `UpdateCommands(dt)` finishes when a list waits), and `dialogue.DialogueStep` wraps a `*dialogue.Runner` as a `flow.Step` for `run: {dialogue: Node}` commands.
- **Built-in `map_event` scene component (`pkg/sceneformat/map_event.go`)**: Registers `MapEventComponent` (`version: 1`, `enabled`, `source` or `FieldEventPages` `pages`) across `SceneSchema(nil)`, `builtinParamComponents`, `builtinEditorComponents` (`pkg/editor/inspector.go`), and `tools/gameschema` (`website/public/schemas/mapevent.v1.json` and `scene.v{1..4}.json`). `BuiltScene.Step` evaluates page selection, enforces `autorun` input blocking, edge-triggers `touch`, handles `action` interaction, runs `parallel` pages concurrently, switches page sprite frames, drives `move` routes through `tile_movement` (`tileMoveRuntime`), emits `map_event.*` signals, and snapshots/restores `map_event` and active `MoveRouteSnapshot` state inside `ControllerSnapshot`.
- **Static validation (`pkg/tooling/assetcheck`)**: Runs `checkVars` before scenes/events so `*.event.yaml` files and inline `map_event` components validate against both `flow.ParseMapEvent` and declared `vars.yaml` names.

## Alternatives considered

- **Breaking `SetCommand.Value` from `int` to `any` and `EventRunner.Update` to return `(bool, error)`**: Would simplify Go callers slightly, but `pkg/flow` is a **Stable** package under `docs/en/stability.md` and `tools/apidiffcheck` rejects incompatible signature or field type changes without a prior deprecation cycle. Keeping `SetCommand.Value int` with `MarshalYAML`/`UnmarshalYAML` plus `Expr string` and exposing `EventRunner.Err()` preserves 100% API compatibility.
- **Migrating `template/rpg2d` in this PR**: The template modules build under `GOWORK=off` against a pinned published commit (`cc3c7a04907f`) in CI, so referencing the new `flow.Commands` / `map_event` symbols before release breaks template CI. Template migration to `map_event` waits for the next release pin bump alongside [controller behavior template migration](2026-12-02-scene-controller-behaviors-1752.md).

## Consequences

- **Benefits**: Designers, agents, and editors can author branching, stateful chests, signs, doors, cutscenes, and NPC tile routes declaratively in YAML with load-time validation, shared `flow.Vars` state, `pkg/expr` conditions/assignments, and lossless mid-event snapshots.
- **Costs**: `pkg/sceneformat` adds runtime imports of `pkg/flow` and `pkg/expr` (both Stable); `template/rpg2d` migration to `map_event` remains a post-release follow-up once `go.mod.tmpl` bumps past this commit.
- **Related notes**: Extends [YAML map-event pages](2026-11-28-flow-map-events.md), [versioned vars.yaml](2026-11-28-flow-vars-switches.md), and [scene controller behaviors](2026-12-02-scene-controller-behaviors-1752.md).
- **Verification**: `pkg/flow/commands_test.go`, `pkg/dialogue/commands_test.go`, `pkg/sceneformat/map_event_test.go`, `pkg/tooling/assetcheck/map_event_test.go`, `gameschema -check`, `internal/repocheck`, `changelog check`, and `verify-notes` pass under `-race` and `-target web`.
