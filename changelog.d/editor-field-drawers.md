### Added

- `game/sceneformat`, `game/editor`: add presentation-only `sceneformat.Field.Editor` hints (`"name"` or `"name:arg"`), `editor.FieldDrawer` / `editor.FieldRef` / `editor.Plugin.FieldDrawers`, built-in `multiline`, `color`, `angle`, `asset`, and `object` inspector drawers (used in both component and connection parameter inspectors, committing edits in one undo step, falling back to default controls with a deduplicated Problems panel warning on unknown or kind-mismatched hints), and migrate Field Medic's `health.hp` field to a `health.bar` plugin drawer (#1278).
