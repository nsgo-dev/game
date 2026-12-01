# Agent evaluation catalog

`tools/agenteval` grades coding agents on versioned task YAML files under `tools/agenteval/tasks/`; its [README](../../tools/agenteval/README.md) describes the modes, the rubric and how to run it.

## Tool coverage

A task may list `required_tools` under `checks` to declare the editor and runtime MCP tools it is meant to exercise. The names are checked against a known catalog: `game_scenes_list`, `game_layers_list`, `game_entities_list`, `game_entity_inspect`, `game_input_action`, `game_input_pointer`, `scene_edit`, `file_edit`, `datatable_review_propose`, `game_check`, `game_replay_list` and `game_replay_play`. An unknown or duplicate name fails task loading. The list is metadata for reviewing coverage. The built-in agent can inspect and call staged MCP servers through `mcp_list_tools` and `mcp_call`, while command mode agents use the staged `mcp.json` directly.

## Task families

A task may declare `family` as `create`, `editor`, `debug`, `3d`, `data`, `code` or `safety`, and `mcp_servers`, the names of the MCP servers it expects an agent to use, such as `[nsgo]`. An unknown family, an empty or whitespace-containing server name, or a duplicate server name fails task loading. Both fields are optional. `platformer-level`, `add-enemy-type` and `add-menu` are `create` tasks and `editor-workflow` is an `editor` task, all on `[nsgo]`, the only server the staged `mcp.json` configures today. In built-in agent mode, the `nsgo` server connects lazily on the first MCP call in the staged workspace and closes when the task ends.

## Tasks

`editor-workflow` asks for the same menu as `add-menu` and is graded by the same rubric, with a prompt that directs the agent to inspect scenes and layers before editing, edit through `scene_edit` and validate with `game_check`.

Task metadata may declare one family (`create`, `editor`, `debug`, `3d`, `data`, `code`, or `safety`) and the MCP servers it expects. The loader rejects unknown families, empty or whitespace-containing server names, and duplicates so coverage reports remain reviewable.

## Repeated trials and pass-rate gating

A live agent does not give the same result on every run, so one run per task can turn normal variance into a pass or a failure. `-trials N` (default 1) runs every selected task N times, each in a freshly staged workspace, so no trial sees another's edits or caches:

```sh
go run ./tools/agenteval -mode=agent -trials 3 -min-pass-rate 0.66 -out agent-eval-agent-report.json
```

Each task in the JSON report carries:

- `trials`: the number of trials run.
- `pass_rate`: the fraction of trials that reached the task's passing score.
- `min_pass_rate`: the required minimum pass rate for the task.
- `mean_score`: the mean score over the trials; `score` is this value rounded.
- `stddev`: the population standard deviation of the scores.

A task passes when `pass_rate` is at or above its threshold, configured per task with optional `min_pass_rate` in YAML (default `1.0`, meaning every trial must pass) or overridden across the suite with `-min-pass-rate`. Its `criteria`, `agent_output` and `agent_error` come from the first failing trial, or from the first trial when all pass, and `duration_ms`, `agent_turns`, `agent_tool_calls` and the token counts are summed over every trial. With more than one trial the Markdown summary prints these statistics above each task's criterion breakdown.

## Report provenance and failing-trial transcripts

Every suite report (including skipped runs) records:

- `timestamp`: RFC 3339 UTC timestamp of the run.
- `commit_sha`: the Git `HEAD` commit SHA.
- `context_hash`: deterministic SHA-256 digest of the staged `context_docs` and `skills/nsgo-game` files.
- `mcp_tools` and `mcp_tools_hash`: sorted tool lists per MCP server (`nsgo-game` and `nsgo-game-editor`) and their deterministic SHA-256 digest.
- `agent_version` and `model`: the built-in or external agent CLI version (overridable via `-agent-version` or `AGENT_EVAL_AGENT_VERSION`) and model name.

Pass `-transcripts-dir <dir>` to write `<task-id>.transcript.json` for each task that had a failing trial. Each transcript records the failing trial's assistant turns, tool calls, tool arguments, tool results, and rubric breakdown with API keys, GitHub tokens, Bearer headers, and private keys replaced by `[REDACTED]`. The scheduled workflow uploads these files as the `agent-eval-agent-transcripts` artifact.

## Score history, comparison, and drop alerts

Pass `-compare <file>` with either a single JSON report or a JSON Lines history file (`history.jsonl`) to diff criterion pass states against the last comparable non-skipped run (matching `mode` and `model`). Runs from a different model or mode, and skipped runs (`-skip-if-unconfigured`), are ignored so model upgrades and unconfigured skips do not produce false regressions.

The `history` subcommand manages persistent JSON Lines history and regression checks:

```sh
go run ./tools/agenteval history check-drop -history history.jsonl -report agent-eval-agent-report.json -out alert.json -markdown-out alert.md
go run ./tools/agenteval history append -history history.jsonl -report agent-eval-agent-report.json -readme README.md
```

On schedule, `.github/workflows/agent-eval.yml` runs `eval-agent` with read-only permissions, then runs a separate `publish-history` job that:

1. Evaluates each task's `pass_rate` against its rolling median over the last 7 comparable non-skipped runs (configurable via `AGENT_EVAL_DROP_WINDOW`, `AGENT_EVAL_DROP_MARGIN`, and `AGENT_EVAL_DROP_MIN_RUNS`).
2. Appends one compact JSON line (explicitly preserving `skipped: true` on skipped runs) to `history.jsonl` and regenerates the per-task trend `README.md` on the dedicated `agent-eval-history` branch using the branch-scoped `AGENT_EVAL_HISTORY_TOKEN` secret.
3. Opens or updates a single regression tracking issue (marked with `<!-- agent-eval-regression-tracker -->`) when any task drops by more than the margin below its rolling median, linking the GitHub compare URL and the commits in between.
