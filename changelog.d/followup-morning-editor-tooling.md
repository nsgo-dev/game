### Fixed

- `pkg/editor`: `editor.yaml` with `agent.builtInFormat: openai` but no `agent.builtInEndpoint` or `agent.builtInModel` is refused instead of sending Chat Completions requests to Anthropic's endpoint with a Claude model ID, and the fast route falls back to `agent.builtInModel` (#2511).
- `game/mcp`: the `game3d_*`, `game_ui_tree` and `game_ui_activate` tools accept empty arguments and refuse trailing data after the argument object, like the bridge's other tools (#2510).
