# Agent Note: ACP agent runner works end to end with real agents

Status: implemented

## Problem

The first `ACPAgentRunner` (#2077) was written against a guessed message shape and its fake agent spoke the same guess, so its tests passed while no real agent could use it. Nothing routed to it. The built-in Gemini CLI, OpenCode and Kimi Code rows had no `acp_args`, so each would start interactively and never answer `initialize`. `session/update` was read at the top level of `params` instead of under `update`, so no message, plan or tool step arrived; plan entries were read as `title` instead of `content`; `session/request_permission` was read as a top-level `toolName`, so the editor's own tools were always rejected; `session/cancel` could not be written while `session/prompt` held the transport lock; `session/resume` was sent whatever the agent advertised; the model was set with an empty `configId` and failed every turn that named a model; and stdio MCP servers lacked the `args` and `env` arrays ACP requires.

## Decision

The runner follows the ACP v1 schema (`agentclientprotocol/agent-client-protocol`, `schema/v1/schema.json`) and the fake agent in `agent_runner_acp_desktop_test.go` speaks that schema, so a test can only pass against the real shape.

- Routing: `defaultCLIAgentRunner` returns `localAgentRunner`, which reads the agent table (`UserAgentDefinitions`: the person's `agents.yaml` rows first, then built-in rows) and runs the row `AgentRequest.AgentKind` names, or the first installed row that is not `explicit_only` when it names none. `claude` and `codex` rows go to `CLIAgentRunner` unchanged; `acp` rows go to `ACPAgentRunner`. `DetectExternalAgentKind` also maps an MCP client name to a built-in ACP row by ID or alias. Built-in rows keep Claude Code and Codex first, so an installation that has either behaves as before.
- Built-in ACP arguments come from each agent's own docs and source: `gemini --acp` with `--experimental-acp` as the fallback for older releases, `opencode acp`, and `kimi acp` with `--acp` as the fallback. An `acp` row without `acp_args` is refused by the format.
- Sessions: `session/resume` when `sessionCapabilities.resume` is advertised, `session/load` when `loadSession` is (its replayed history is dropped), and otherwise, or when the agent cannot continue the stored ID, `session/new`. The stored ID may belong to another agent, which is why a failed continue falls back instead of failing the turn.
- Model and effort: set only when the session's `model` / `thought_level` config option (or Gemini CLI's older `models` list with `session/set_model`) offers the value; otherwise the agent keeps its default. The composer's model IDs are often another agent's, and failing the turn for that helps nobody. `model_flag` is a launch flag, not a config ID.
- Events: message chunks are joined into one message (the panel adds a line break between message events), thoughts are dropped, `plan` entries become `PlannedSteps` on a text-less message event so no empty step is added, tool call statuses map to running, done and failed, and token counts come from the prompt response's `usage`. `usage_update` reports context-window occupancy, which summing would overcount, so it is not mapped.
- Cancel: the agent process runs under its own context. Cancelling the turn sends `session/cancel`, waits up to `acpCancelGrace` (10 s) for the `cancelled` answer, and returns `ctx.Err()`; the process is stopped when the runner returns, after `acpExitGrace` for a clean exit.
- Fallback argument sets are tried only for failures before `session/prompt` is sent, and never after the turn's context is cancelled.

## Alternatives considered

Routing ACP only for explicitly named agents and never in auto mode would keep auto mode exactly as before even on machines with neither Claude Code nor Codex, but the auto order already prefers both, and a machine with only an ACP agent then gets a working composer instead of "no supported external agent CLI".

Mapping `usage_update` to usage events, as #1935 proposed, would report something for agents that omit `usage` from the prompt response, but the field is context size, and Gemini CLI sends it after every model call, so the weekly token totals would be wrong by an order of magnitude.

Leaving OpenCode off the table was weighed because its default permissions allow edits and shell commands without asking and it loads the project's own OpenCode configuration, so the permission answer cannot hold it to the launch policy. It stays a built-in row because #1935 names it. It first also ran as the first installed agent, so a machine with OpenCode and neither Claude Code nor Codex ran it automatically; the follow-up marks the built-in row `explicit_only`, so the composer passes over it in auto mode and runs it only when a request names it (OpenCode is the connected MCP client) or the person writes an `opencode` row in `agents.yaml`. A row the person writes counts as their choice unless it sets `explicit_only: true` itself. Hard-coding the `opencode` ID in `pick` was rejected: a flag on the row is visible in the format, lets the person mark their own rows, and keeps Gemini CLI and Kimi Code rows unchanged. With only OpenCode installed, the auto-mode error names it and says why it was passed over, which is what the Agent panel shows.

## Consequences

Gemini CLI and Kimi Code can run composer turns as the first installed agent, and OpenCode when it is named, with plans and tool steps in the Agent panel. The permission policy depends on how each agent names MCP tools: Gemini CLI's `_meta`, `mcp__server__tool` and OpenCode's `server_tool` names are recognised; Kimi Code sends neither a name nor a kind, so its calls to editor tools are rejected until it does. Thread titles from `session_info_update` are not mapped, because `AgentEvent` has no title event. A slow or stuck agent delays a cancelled turn by up to 10 seconds.

## Verification

`agent_runner_acp_desktop_test.go` starts the test binary as a fake ACP agent and covers a new session with the exact `mcpServers` sent, `initialize` without `fs` or `terminal`, model selection through the config option, message, plan, tool and usage mapping, the permission answers for an editor tool and an edit, resume and load per advertised capability, falling back to a new session, each non-final stop reason, cancel during the prompt, fail-closed permission, fallbacks before the prompt only, routing by agent table, OpenCode never chosen in auto mode but run when named or written by the person (`TestLocalAgentRunnerRunsOpenCodeOnlyWhenNamed`), and `ACPAgentRunner` without definitions skipping explicit-only built-in rows. `agent_table_conformance_test.go` and `format_errors_test.go` cover `agents.yaml` with `formattest` and `loaderrtest`.
