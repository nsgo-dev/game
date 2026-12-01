### Fixed

- `game/editor/editormcp`: a tool call that reaches the editor several times, such as `scene_edit`, sends one change notice per resource when it ends, instead of sometimes also sending the states between its steps, such as the selection while the agent's step still held the new object.
