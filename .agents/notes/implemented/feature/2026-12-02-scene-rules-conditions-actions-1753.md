# Agent Note: Scene rules with expr conditions, expression args, and built-in scene/game actions

Status: implemented

## Problem

Earlier work added `ConnectionDoc.When` with a minimal three-token comparator in [Conditions on scene connections](2026-11-28-scene-rule-conditions.md), leaving the core of #1753 unfinished: `when` did not use `pkg/expr` (#1364) or `flow.Vars` (#1754), connection arguments could not be expressions, no built-in `scene.*` or `game` target actions existed, `game check` did not validate variable names or expression types in connections, and the editor inspector could not edit `when` or wire built-in actions. Simple gameplay loops like collecting coins still required Go component types and handlers.

## Decision

Keep everything inside `SceneDoc.Connections` (no new file format, deterministic document order, lossless YAML round-trip) and complete the scene rules model across `pkg/sceneformat`, `pkg/tooling/assetcheck`, and `pkg/editor`:

- **Shared `pkg/expr` evaluation for `when` and expression `args`** (`pkg/sceneformat/rules.go`): `parseWhen` validates syntax via `expr.CheckSyntax`, and `compileWhen` / `parseArgExpr` type-check expressions via `expr.ParseVars` whenever variable declarations (`ParseOptions.Vars` or `ConnectOptions.Vars`/`VarsDoc`) are supplied. `RuleContext` gains `Vars *flow.Vars` and `Funcs map[string]expr.Func` alongside its existing `Numbers`/`Strings`/`Bools` maps, exposes per-object `self.<key>` variables and event metadata (`event.other`, `event.trigger`, `source.id`, `target.id`), and keeps backward compatibility for legacy bare-word string comparisons (`mode == combat`) when `mode` is a string variable.
- **Built-in `scene` handler set on every object** (`scene.destroy`, `scene.spawn`, `scene.set`, `scene.show`, `scene.hide`, `scene.emit`): always written qualified (`scene.<name>`) so they never shadow or collide with component handlers or alter unknown-handler diagnostics for bare names. `BuiltObject` gains `Hidden bool` (propagated via `BuiltObject.Sync` without mutating `Doc.Alpha`, and checked in `BuiltLayer.DrawObjects` for emitters/skeletons), `BuiltScene` retains its `AssetResolver` for `scene.spawn`, and `scene.<event>` works as a built-in custom event namespace on any live object for `scene.emit` chaining.
- **Built-in `game` target** (`to: game`, `GameTargetID`): exposes `vars.set`, `vars.add`, `sound.play`, `scene.change` (with validated named transitions via `SceneTransition` and `SceneManagerChanger` over `scene.Manager`), and `save.slot` (with `SaveVarsSlot` over `save.Store` and `flow.Vars`). Static `Resolve`, runtime `BuiltScene.Instantiate`, and `InstancePool` preserve `to: game` without prefixing it when `"game"` is not an object of the instanced scene.
- **Load-time and `game check` validation**: `Validate` refuses unknown `game` or `scene.*` handler names, invalid `scene.set` object properties, unknown `scene.spawn` layers, and unknown `scene.change` transitions even without a `ComponentRegistry`. `ParseOptions.Vars`/`Funcs`, `ValidateConnectionsWith`, and `ConnectWith` check variable names and expression result kinds at load and connect time. `assetcheck` now loads `vars.yaml` before checking scenes so `game check` validates `when`, expression `args`, and `vars.set`/`vars.add` against project `vars.yaml` both with and without an editor component registry.
- **Distinct rules on the same event and handler**: duplicate connection keys now include canonical arguments and trimmed `when`, allowing multiple `vars.add`/`scene.set` calls or opposite `when` branches on one event while still refusing identical duplicates.
- **Editor inspector** (`pkg/editor/connections.go`, `pkg/editor/inspector_connections.go`): exposes `game` in the Target selector, built-in `scene.*` and `game` handler quick-pick chips, dynamic scalar/expression `value` editing for `scene.set`/`vars.set`, and an undoable `When` expression input (`inspector-conn-when`) with row display.
- **Example scene**: `pkg/sceneformat/testdata/collect_coins/` implements a complete collect-the-coins level (physics movement, bobbing coins, conditional trigger pickup, expression scoring, spark spawning, coin destruction, sound cues, checkpoint save slot, victory gate hide, and fade scene switch) with zero game-specific Go components or handlers.

Related notes: [Conditions on scene connections](2026-11-28-scene-rule-conditions.md) (partially superseded — `when` syntax upgraded from three-token comparator to `pkg/expr` while retaining backward compatibility), [One deterministic expression language for content](2026-11-30-expr-1364.md), and [Editor connections panel in the inspector](2026-11-25-editor-connections-panel.md).

## Alternatives considered

### Allow bare handler names for built-in `scene` actions (e.g. `handler: destroy`)

Strongest argument: shorter YAML for common actions like `destroy` or `hide`.

Rejected because bare built-in handlers would pollute every object's handler namespace, risk ambiguity with user-defined components declaring `show`/`hide`/`set`, and change existing `(it has: ...)` error diagnostics on objects with no handlers. Requiring `scene.<name>` matches the proposal in #1753 and keeps component and built-in namespaces cleanly separated.

### Accept any string on numeric/bool handler params as a deferred expression without `Vars`

Strongest argument: allows writing bare variable names like `speed: "base_speed"` without passing `Vars` to `ParseWith` or `Connect`.

Rejected because without `Vars` an accidental string literal like `speed: "fast"` is indistinguishable from a bare variable name and would silently pass validation instead of failing with `want float`. Requiring either a `Vars` schema (which strictly validates all variable names via `expr.ParseVars`) or expression syntax (`+`, `*`, `()`, etc.) when `Vars` is omitted catches typos immediately while allowing `value: "score * 2"` in both modes.

### Store `scene.hide` visibility by mutating `ObjectDoc.Alpha` to `0`

Strongest argument: avoids adding a `Hidden` field to `BuiltObject`.

Rejected because hiding an object whose authored `Alpha` is `0.5` would lose `0.5` on `scene.show` and dirty the document's authored opacity. Tracking `BuiltObject.Hidden` (and `Signals.IsHidden`) preserves `Doc.Alpha` losslessly and propagates cleanly to descendants, sprites, emitters, skeletons, and ECS `Transform2D.Hidden`.

## Consequences

- **Benefits**: authors and agents can build complete 2D gameplay loops (collect, score, spawn FX, hide/show, trigger animators, play sound, save slots, switch scenes) purely in plain-text YAML scenes and `vars.yaml`, with deterministic execution order, load-time/`game check` validation, and full editor inspector support.
- **Costs and boundaries**: `pkg/sceneformat` now imports stable `pkg/expr`, `pkg/flow`, and `pkg/scene` (no circular imports or stability-tier violations). Host apps using `sound.play`, `scene.change`, or `save.slot` must wire `GameActions` callbacks (e.g., via `SceneManagerChanger` and `SaveVarsSlot`); missing callbacks return a descriptive error from `Emit`/`Flush` rather than silently no-oping.
- **Verification**: `pkg/sceneformat/scene_rules_test.go` covers every built-in `scene.*` and `game` handler, `animator.setState`/`trigger`, `when` true/false with custom `Funcs`, expression `args`, load-time refusals, deterministic multi-connection ordering, prefab instancing with `to: game`, and the end-to-end `testdata/collect_coins` game; `pkg/tooling/assetcheck/connections_test.go` verifies `vars.yaml` + scene rule checks; `pkg/editor/connections_test.go` verifies editing `when` and wiring built-in handlers in the inspector with Undo/Redo.
