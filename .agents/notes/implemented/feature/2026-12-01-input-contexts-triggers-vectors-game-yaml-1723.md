# Agent Note: Input contexts, vectors, triggers and modifiers in game.yaml and fixed-step evaluation

Status: implemented

## Problem

Prior increments for #1723 added runtime mapping contexts and `VectorBinding` ([mapping contexts and vectors](2026-11-29-input-contexts-vectors.md)) and the serializable `TriggerSpec` vocabulary ([input trigger descriptors](2026-11-30-input-context-trigger-spec-1723.md)), leaving four parts open: `Actions` did not evaluate triggers or report action phases, `Actions.Save`/`Load` persisted only top-level `Bind` bindings, `game.yaml` had no `input.contexts`, `input.vectors` or per-binding `trigger`/`modifiers` schema, and the editor Input Map page did not display mapping contexts.

## Decision

Complete #1723 while keeping `pkg/input` strictly backward-compatible as a stable package:

- **Fixed-step trigger and modifier evaluation in `pkg/input`**: Keep `Input`, `VectorBinding`, and `TriggerSpec` unchanged and comparable. Add `ActionBinding` (`Input`, `*TriggerSpec`, `[]Modifier`), `ActionPhase` (`PhaseNone`, `PhaseStarted`, `PhaseOngoing`, `PhaseTriggered`, `PhaseCompleted`, `PhaseCanceled`), `Modifier` (`negate`, `swizzle`, `scale`), `VectorSpec` (axes, four directional actions, and/or left/right gamepad stick), `BindAction`, `BindVectorSpec`, `Phase`, and `InputContext.ActionBindings`. Evaluate all five trigger kinds strictly on integer step counts derived from `Actions.StepRate()` inside `Actions.Step()` using precomputed topological order and symmetric chord cycle detection rebuilt only in `rebuildLive()`, so steady-state `Step()` allocates zero times and replays remain bit-identical. Repeat triggers enforce at least one released step between pulses so `JustPressed` and `replay.Recorder` / `replay.Player` observe every pulse.
- **Per-context rebinding and persistence in `pkg/input/storage.go`**: Add `BindInContext`, `BindActionInContext`, `UnbindInContext`, `ContextBindings`, `ContextActionBindings`, `AllContexts`, and forwarding wrappers on `Player`. Extend the version 1 JSON schema with optional `contexts`, `vectors`, and per-binding `trigger`/`modifiers` keys (omitted when unused so existing saves stay byte-identical). `Load` merges saved actions into already-pushed contexts without overwriting their runtime `enabled` flag or `priority`, while `LoadReplace` restores the saved context set and flags verbatim.
- **`game.yaml` schema additions in `pkg/project`**: Add `Input.Contexts` (`InputContext{Name, Priority, Enabled, Actions}`), `Input.Vectors` (`Vector{Name, X, Y, Left, Right, Up, Down, Stick, DeadZone, Axial, Sensitivity, InvertX, InvertY, Normalize, Modifiers}`), and `Binding.Trigger` / `Binding.Modifiers`. Validate every field strictly: refuse unknown fields, mismatched per-kind fields, non-finite or negative `scale`/`x`/`y`/`deadZone`/`sensitivity`, negative trigger durations, non-positive repeat intervals, undeclared action/axis references, chord self-references, and chord cycles. Wire `File.BindInput` to bind contexts (honoring `enabled: false`), triggers, modifiers, and vectors, and regenerate `website/public/schemas/game.v1.json`.
- **Editor Input Map Contexts tab**: Add `InputMapTabContexts` (`input-tab-contexts`), `InputContexts` / `AddInputContext` / `SetInputContext` / `DeleteInputContext` / `InputVectors` / `AddInputVector` / `DeleteInputVector` through `EditProject`, and EN/ZH locale keys so authors view and edit contexts with Undo/Redo.

## Alternatives considered

### Adding `Trigger` and `Modifiers` fields directly onto `input.Input`

Strongest argument: a single struct carries both physical input and trigger/modifier metadata, avoiding a separate `ActionBinding` type. Rejected: `pkg/input` is stable and `input.Input` is comparable (used with `==` and `slices.Contains` for physical-input consumption across contexts); adding a slice field would break comparability and fail `tools/apidiffcheck`, and physical-input consumption must match by physical device input rather than by trigger parameters.

### Adding `Modifiers []Modifier` directly onto `input.VectorBinding`

Strongest argument: keeps one vector struct instead of adding `VectorSpec` and `SetVectorModifiers`. Rejected for the same stability reason: `input.VectorBinding` is currently comparable in stable `pkg/input`, so adding a slice field would be an incompatible API change.

### Restoring saved `enabled` flags during `Actions.Load` merge

Strongest argument: `Save` and `Load` would mirror runtime context state identically. Rejected: games commonly save rebindings from a pause/settings menu where the `menu` context is enabled; merging `enabled: true` on next launch would leave the menu active at startup. Preserving runtime `enabled`/`priority` on merge while applying saved flags in `LoadReplace` avoids that trap.

## Consequences

- **Benefits**: Games author contexts, 2D vectors, triggers and modifiers declaratively in `game.yaml`, inspect contexts in the editor, persist player rebindings per context, and get zero-allocation, bit-identical fixed-step trigger evaluation in live play and `pkg/replay` recordings without breaking any existing `game.yaml` file or stable `pkg/input` API.
- **Costs**: `pkg/project.Binding` becomes non-comparable (experimental package; recorded under `### Changed` in `changelog.d/`), and `Actions` now tracks per-binding trigger buffers when triggers or modifiers are configured (bypassed completely on the legacy fast path when none are configured).

## Verification

- `GOFLAGS=-race go tool nsgo test ./pkg/input ./pkg/project ./pkg/replay`
- `go tool nsgo test ./pkg/editor -- -run TestInputMapPanel`
- `go run ./tools/gameschema -check`
- `go run ./tools/changelog check && bun run verify-notes`
- `go tool nsgo test ./internal/repocheck`
