# Agent Note: Declarative screen data bindings

Status: implemented

## Problem

Screen files could describe layout and localization keys, but dynamic values required string lookups and per-frame widget mutation in game code. Games kept an unreviewable mapping from game state to widget properties in Go.

## Decision

`ScreenNodeDoc.Bind` stores a deterministic map from supported node properties to dotted source paths. Parsing rejects empty, whitespace-padded and control-containing keys or paths, paths with empty segments, properties the node type cannot apply, and a node that sets both `textKey` and `bind.text` (the two text sources would overwrite each other on every locale refresh). Clone makes a defensive map copy.

`gameui.Bindings` is a dotted-path registry with typed `String`, `Int` and `Bool` getters, lazily evaluated function sources (`Func`) and subscriptions. `Set` notifies subscribers synchronously with the new value; a function source is evaluated before notification, so subscribers never see the function itself.

`BuildScreen` (or `BuiltScreen.ApplyBindings`) validates every built record against the registry, not only `ScreenDoc.Nodes`, so bindings that come from expanded prefab instances are checked too. It applies initial values, then updates widgets after each `Set`. `BuiltScreen.Dispose` removes the subscriptions.

Property support is exactly what `applyBindingValue` can apply: `visible` on every node, `text` on label, button and touch_button, `enabled` on button, touch_button, slider, toggle and text_field, `count` on sprite_row, `value` on image_progress, progress_bar and slider, and `state` on toggle. An earlier draft also accepted `args` and `enabled` on every node; both validated and silently did nothing, so they were removed.

A `visible` binding writes the record's application visibility (`appHidden`) and applies it together with `deviceHidden`, the same bookkeeping `SetHidden` and state overrides use, so a node filtered out by `deviceClasses` stays hidden on a non-matching device class.

## Consequences

HUD data flow is reviewable in YAML and does not require a per-frame polling loop. Callers own value registration and can dispose a screen without retaining callbacks. Subscriber callbacks run on the goroutine that calls `Set`, so games update bindings from the UI thread like any other widget mutation. A value of the wrong type for a property (for example a string for `visible`) leaves the widget unchanged rather than failing at runtime.

## Alternatives considered

- Mutating widgets from game loops, which duplicates screen wiring and can drift from the authored layout.
- Polling every binding on every frame, which adds work even when values are unchanged and obscures update ownership.
- One typed field per node property in the schema, rejected because each new bindable widget property would need a schema change.
- Letting `bind.text` win over `textKey` silently, rejected because the authored file would not say which source is displayed after a locale change.

## Verification

`TestScreenBindingRoundTrip` round-trips bind maps. `TestScreenBindingsApplyAndUpdate`, `TestScreenBindingsDisposeStopsUpdates`, `TestScreenVisibleBindingKeepsDeviceClassFilter`, `TestScreenBindingsFuncUpdateEvaluatesSource` and `TestScreenBindingsRejectUnsupportedProperties` cover runtime application, disposal, device-class interaction, function-source updates and parse-time rejection.
