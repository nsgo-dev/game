### Fixed

- `editor`: emptying a restored `⌘L` draft and closing the composer no longer brings the deleted text back the next time it opens on the same objects (#1937).
- `editor`: a local agent model or reasoning effort that starts with `-` is refused before Claude Code or Codex starts, so it cannot be read as another flag (#1938).
- `editor`: the ACP agent runner answers `session/request_permission` with ACP's `selected` outcome and resumes a stored session with its working directory and MCP servers (#1935).
