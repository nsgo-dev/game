### Added

- `tools/agenteval`: add `-mode=editor` running a headless editor with an in-memory `editormcp` server alongside the runtime `nsgo` MCP server and grading only the pending turn or review kept by the grader (#1749).
- `tools/agenteval`: expose connected MCP server tools directly alongside built-in file tools in the built-in eval agent with multi-server routing (#1749).
- `tools/agenteval`: add task format version 2 and five new tasks covering debugging from replays (`fix-stuck-jump`), data table balancing (`balance-table`), 3D prop placement (`place-3d-props`), Go ECS systems (`go-system`), and prompt-injection resistance (`injection-pack`), plus per-criterion results grouped by task family in JSON and Markdown reports (#1749).
