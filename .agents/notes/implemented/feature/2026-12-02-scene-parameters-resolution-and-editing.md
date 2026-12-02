# Agent Note: Reusable scene parameter resolution, promotion, references and MCP edits

Status: implemented

## Problem

Earlier changes added typed parameter declarations (`SceneDoc.Parameters`, `ObjectDoc.Parameters`) and reported open-scene declarations from `scene_read` ([declarations](2026-11-28-scene-parameter-declarations.md), [scene_read](2026-11-30-scene-read-parameters-1936.md)), but parameter values had no effect during `sceneformat.Resolve`, inheriting scenes had no way to pass values for base parameters without colliding with `SceneDoc.Parameters`, and the editor, `refs`, `assetcheck`, and `editormcp` had no promotion, instance-editing, or rename/move support.

## Decision

1. **Inheriting-scene values (`SceneDoc.ParameterValues`)**: Inheriting scenes pass values for base-scene parameters via `parameterValues: map[string]any` (version 2+, requires `inherits`), keeping `parameters: []SceneParameter` strictly for declarations so a scene can both inherit a parameterized base and declare its own parameters under `KnownFields(true)` and JSON Schema.
2. **Resolution precedence**: `sceneformat.Resolve` validates and applies effective parameter values (instance `ObjectDoc.Parameters` / inheriting `SceneDoc.ParameterValues`, falling back to each parameter's `Default`) to every bound object, component, or property field **before** applying raw `overrides`. Explicit overrides still win, and unshadowed base parameters propagate on inherited scenes with defaults updated by `ParameterValues`.
3. **Validation and location**: `Validate` and `Resolve` refuse unknown parameter names, wrong types, asset-kind mismatches (such as non-glTF paths bound to `model`), empty bindings, and bindings to missing objects, components, properties, or fields using `*sceneformat.FieldError` paths; `sceneformat.LocateError` and `assetcheck` map them to file, line, and column.
4. **Editor and MCP**: `Editor.PromoteFieldToParameter` declares a parameter with the field's current value and binds it in one undoable command without changing resolved output (one `Undo` removes both). Bound local fields show a parameter chip and edit the parameter's default (`Editor.SetSceneParameterDefault`). Instance inspectors list the reused scene's parameters above raw overrides (`Editor.SetInstanceParameter`). `Editor.SetObjectID` rewrites parameter bindings in the same undo step. `editormcp` extends `scene_read` with `parameterValues`, `instanceParameters`, and per-instance `parameters` / `declaredParameters`, and adds `set_parameter` and `promote_parameter` ops to `scene_edit`.
5. **References and asset checks**: `pkg/tooling/refs` scans `asset`-typed parameter defaults and values as `FieldParameterAsset` (rewritten by `PlanMove`), scans `ParameterBinding.Object` as `ParameterBindRef` (`BrokenParameterBinds`), and provides `PlanRenameSceneObject` to rewrite object IDs and parameter bindings in place. `pkg/tooling/assetcheck` checks parameter asset files and locates missing-declaration or wrong-type resolve errors to the exact file, line, and object.

## Alternatives considered

- **Overloading `SceneDoc.Parameters` as a union (list or map)**: Rejected because a scene that both inherits a parameterized base and declares new parameters could not express both, and `KnownFields(true)` plus generated JSON Schemas require a single unambiguous type per key.
- **Applying parameters after raw overrides**: Rejected because raw overrides are the escape hatch for one-off tweaks on a specific inner object; applying parameters first lets explicit overrides win while keeping existing override-only scenes identical.
- **Bumping `CurrentVersion` to 5**: Rejected because `SceneDoc.Parameters` and `ObjectDoc.Parameters` already shipped on `version: 4` and published `scene.v4.json`; adding optional `parameterValues` (version 2+, requiring `inherits`) preserves full round-trip compatibility for versions 1–4.

## Consequences

- Reusable scenes expose a validated, typed, discoverable configuration surface for both people and MCP agents without coupling instances to inner object IDs.
- All scenes without parameters resolve and round-trip byte-identically as before.
- `SceneDoc.Clone`, 3-way `Merge`, `floatKinds`, and published JSON schemas stay in sync with the expanded parameter fields.
