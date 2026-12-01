### Added

- `tools/agenteval`: add per-task pass-rate gating (`min_pass_rate` in task YAML and `-min-pass-rate`), stamp reports with MCP server tool lists and hashes (`mcp_tools`, `mcp_tools_hash`), staged docs/skill hash (`context_hash`), `agent_version`, and `timestamp`, write scrubbed failing-trial transcripts (`-transcripts-dir`), accept JSON Lines history in `-compare`, add `agenteval history` (`append`, `check-drop`, `render-readme`), and publish scheduled history, trend summaries, and rolling-median regression tracking issues on Depot CI (#1750).
