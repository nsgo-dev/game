### Added

- Claude Code and Codex plugins at the repository root (`.claude-plugin/`, `.codex-plugin/`, `.agents/plugins/marketplace.json`) that install the `nsgo-game` skill, a new `nsgo-game-onboarding` skill, and the editor's (`nsgo-game-editor`, `go tool game mcp`) and running game's (`nsgo-game`, `go tool nsgo mcp`) MCP servers in one step (#1947).
- `game mcp prompt [-host claude|codex|other]` prints a setup prompt for an agent that keeps existing MCP servers, installs only what is missing, and proves the editor connection with a read-only `selection_get` call before reporting it connected (#1947).
