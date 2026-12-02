### Added

- `pkg/input`: fixed-step trigger evaluation (`hold`, `tap`, `doubleTap`, `chord`, `repeat`) and lifecycle phases (`Actions.Phase` / `Player.Phase`: `PhaseNone`, `PhaseStarted`, `PhaseOngoing`, `PhaseTriggered`, `PhaseCompleted`, `PhaseCanceled`), per-binding value modifiers (`ModifierNegate`, `ModifierSwizzle`, `ModifierScale`, `ApplyModifiers`), `BindAction` / `ActionBinding`, 2D `VectorSpec` (`BindVectorSpec` over axes, four directional actions and/or a gamepad stick), per-context rebinding (`BindInContext`, `BindActionInContext`, `UnbindInContext`, `ContextBindings`, `ContextActionBindings`, `AllContexts`), per-`Player` context/vector/phase wrappers, and per-context/trigger/modifier/vector persistence in `Actions.Save` / `Load` / `LoadReplace` (#1723).
- `pkg/project`: `game.yaml` `input.contexts`, `input.vectors`, and per-binding `trigger` and `modifiers` with strict schema validation (refusing non-finite/negative values, mismatched fields, chord self-references and chord cycles), canonical YAML round-trip, `BindInput` wiring, and updated `game.v1.json` schema (#1723).
- `pkg/editor`: Input Map panel Contexts tab showing and editing declared `game.yaml` mapping contexts (name, priority, enabled state and action summary) with Undo/Redo support (#1723).

### Changed

- `pkg/project`: `project.Binding` now carries optional `Trigger *Trigger` and `Modifiers []Modifier` fields, making `project.Binding` non-comparable (#1723).
