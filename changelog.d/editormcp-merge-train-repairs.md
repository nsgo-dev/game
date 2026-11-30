### Fixed

- `editormcp`: `scene_edit` with `set` edits instanced and inherited objects through their overrides instead of refusing them as missing (#1934).
- `editormcp`: an agent call sends one change notice per resource with its final revision instead of one for each intermediate selection state (#1929).
- `editor`: the scene tree's context menu and the inspector edit a locked object again, as a lock only guards it in the viewports (#1929).
