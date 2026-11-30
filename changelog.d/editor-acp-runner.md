### Added

- `editor`: the composer's local route picks its agent from the agent table, the built-in rows and a per-user `agents.yaml` beside `editor.yaml` (`ParseAgentDefinitions`, `EncodeAgentDefinitions`, `UserAgentDefinitions`), and runs Gemini CLI (`gemini --acp`), OpenCode (`opencode acp`) and Kimi Code (`kimi acp`) over the Agent Client Protocol (#1935).

### Fixed

- `editor`: the ACP agent runner reads `session/update` notifications and `session/request_permission` requests in the shape ACP defines, so messages, plans, tool steps and usage reach the Agent panel and calls to the editor's own MCP tools are allowed; stopping a turn sends `session/cancel` while the prompt is in flight; resuming uses `session/resume` or `session/load` only when the agent advertises it; and the MCP servers it passes carry ACP's required `args` and `env` (#1935).
