### Security

- `pkg/editor`: the composer no longer starts OpenCode just because it is the only agent installed. Its default permissions let it edit files and run commands without asking, so the built-in `opencode` row is `explicit_only` and runs only when OpenCode is the connected MCP client or the person writes its row in `agents.yaml`; the Agent panel's error says why it was passed over. `agents.yaml` rows accept `explicit_only` (#1935).
