# Agent Note: Field.Editor Hint Contract and Per-Field Property Drawers

Status: implemented

## Problem

Registered component fields (`sceneformat.Field`) previously carried only schema and validation metadata (`Name`, `Kind`, `Default`, `Min`, `Max`, `Step`, `Enum`, `Doc`). The scene editor's generic component inspector (`pkg/editor/inspector.go`) and connections inspector (`pkg/editor/inspector_connections.go`) picked controls solely from `Field.Kind`, and the only plugin hook was a whole-component `editor.Inspector` (`Plugin.Inspectors`) that replaced every field of the component at once. Authors could not reuse a single specialized control (such as a color picker, angle dial, asset picker, object picker, or plugin-defined meter) across multiple components without rewriting entire component sections and losing generic row labels, `Doc` tooltips, override markers, revert buttons, and filter matching.

## Decision

Introduce a presentation-only `Field.Editor string` hint in `pkg/sceneformat` and a per-field drawer registry (`FieldDrawer`, `FieldRef`, `Plugin.FieldDrawers`) in `pkg/editor`, extending the editor plugin contract established in [Editor plugin contract and lifecycle](2026-12-01-editor-plugin-contract-lifecycle-1273.md).

### Presentation-only hint contract (`pkg/sceneformat`)

- `Field.Editor` holds `"name"` or `"name:arg"` (empty keeps the kind's default control).
- `ComponentRegistry.Register` validates `Field.Editor` on both component fields and handler parameters: it refuses spaces, control characters, and an empty drawer name before `:` (for example `":.png"`).
- `Field.Editor` **never** changes the on-disk YAML shape, runtime validation (`CheckField`, `ParseWith`, `Resolve`), `editormcp`'s `object_set_field`, or generated scene JSON schemas (`tools/gameschema`). Tools remain free to ignore hints they do not implement, and scenes load identically regardless of which editor plugins are built into a binary.

### Drawer lookup, precedence, and fallback (`pkg/editor`)

- Built-in drawers (`multiline`, `color`, `angle`, `asset`, `object`) use bare names without dots and are registered in `pkg/editor/field_drawers.go`.
- Plugin drawers in `Plugin.FieldDrawers` must be named `"<plugin>.<name>"` (no spaces, control characters, or `:`), must declare a non-empty valid `Kinds []sceneformat.FieldKind` slice, and must supply a non-nil `View`. `RegisterPlugin` clones `Kinds` and refuses duplicates within a plugin or across registered plugins.
- Whole-component `Plugin.Inspectors` **always** wins over per-field drawers for its component.
- In both the generic component inspector and the connections inspector, drawer lookup runs before numeric `scrubFieldRow` and `registeredFieldControlFor`. Replacing only the control keeps the generic row's label, `Doc` tooltip, override dot, revert button, and filter matching intact.
- `fieldDrawerControl` executes `drawer.View` inside `cx.Untrack` so a drawer reading an initial value from `f.Get()` or `rev.Get()` at mount time cannot accidentally subscribe the parent `sectionsNode` or `paramsView` `core.Dynamic` block to `rev` (which would remount every control and close popups on unrelated notifications).
- `inspectorSchemaKey` and `paramSchema` include the resolved drawer owner and hint string (or `"fallback"`) for fields with `Field.Editor != ""`, so toggling a plugin on or off remounts affected fields without remounting during ordinary value edits.
- When `Field.Editor` is unknown (including when the providing plugin is disabled) or its drawer does not accept `Field.Kind`, the inspector falls back to the kind's default control and records a deduplicated `"warning: ..."` entry once per `(owner, field, hint)` in `Editor.problems.drawerProblems`, merged into `Editor.Problems()` and the Problems panel without ever blocking scene opening. Turning on a plugin that resolves a recorded warning prunes it immediately; `SetComponentRegistry` and project switches clear stale drawer warnings.
- Field Medic (`examples/fieldmedic`) declares `Editor: "health.bar"` on `health.hp` and provides `health.bar` via `healthplugin.Plugin().FieldDrawers`, letting `health.max` use the generic numeric inspector row.

## Alternatives considered

1. **Add specialized `FieldKind` values (`FieldColor`, `FieldAsset`, `FieldAngle`, `FieldObject`) to `pkg/sceneformat`.**
   - Strongest argument: `sceneformat` could validate hex colors, asset paths, or object IDs at parse time without extra hints.
   - Rejected because specialized kinds cannot be extended by third-party plugins (such as `health.bar`), would bloat `FieldKind` and JSON schema generation for every new UI widget, and would couple presentation changes to breaking scene-format validation changes.
2. **Fail `OpenScene` / `SetComponentRegistry` on unknown `Field.Editor` hints.**
   - Strongest argument: typos in `Field.Editor` would fail fast at startup.
   - Rejected because projects routinely open in `go tool game editor` without game-specific plugins linked in, or with a plugin temporarily disabled in `game.yaml`. Falling back to the default control with a single Problems-panel warning keeps scenes editable everywhere while still surfacing typos and kind mismatches.
3. **Store drawer hints in a separate sidecar map on `Editor` instead of `sceneformat.Field.Editor`.**
   - Strongest argument: keeps `pkg/sceneformat` completely untouched.
   - Rejected because the component author (often a runtime or shared component package that does not import `pkg/editor`) is the one who knows a string field represents a color, multiline note, or `.png` asset. Putting a presentation-only hint string on `sceneformat.Field` keeps component definitions self-describing without importing `pkg/editor` into game binaries.

## Consequences

- **Benefits**: One built-in or plugin drawer serves every component and connection handler parameter that declares the hint, while preserving generic inspector UX (labels, tooltips, overrides, filtering, one-step undo) and keeping game binaries free of `pkg/editor` imports.
- **Costs / trade-offs**: Because `Field.Editor` is presentation-only, runtime scene validation does not enforce drawer-specific formats (for example, a hand-edited YAML string on a `color` field still parses as a string unless the component itself validates it). Unknown or mismatched hints are detected when a component or handler is inspected rather than at `ComponentRegistry.Register` time, because plugin drawers may be registered or enabled after the component registry is constructed.
- **Verification**: Covered by `TestFieldEditorHintValidation` in `pkg/sceneformat`, `TestRegisterPluginFieldDrawerValidation`, `TestBuiltinFieldDrawersEditAndSingleUndoStep`, `TestPluginFieldDrawerAndWholeInspectorPrecedence`, `TestFieldDrawerUnknownAndKindMismatchFallbackAndProblems`, and `TestConnectionsInspectorUsesFieldDrawers` in `pkg/editor`, plus Field Medic's `healthplugin` and `cmd/editor` tests.
