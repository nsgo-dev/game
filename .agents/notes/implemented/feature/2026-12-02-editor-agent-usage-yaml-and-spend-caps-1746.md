# Agent Note: Editor agent usage.yaml ledger, spend caps, prompt caching, and automation limits

Status: implemented

## Problem

Issue #1746 builds on the per-computer storage layer in [Agent spend counters and caps in editor.yaml](2026-11-28-agent-spend-caps.md) and the multi-provider built-in runner in [Built-in agent provider formats, shared client, and local models](2026-11-30-builtin-agent-openai-1747.md). Even with weekly counters in `editor.yaml`, the editor still lacked:

- Persistent per-turn, per-thread, and per-automation token and cost totals alongside an author-editable per-model price table.
- Prompt-cache markers and cached-token accounting in the built-in runner and CLI stream parsers (`total_cost_usd`, Anthropic `cache_read_input_tokens` / `cache_creation_input_tokens`, OpenAI `prompt_tokens_details.cached_tokens`, Codex `cached_input_tokens`).
- Enforcement of person-only caps (`weeklySpendLimitUSD`, `requestSpendLimitUSD` / Claude Code `--max-budget-usd`, `toolCallLimit`, and `automationDailyRunLimit`) across both interactive turns and automations.
- Tool-schema trimming in the built-in runner so small tasks (such as ⌘L Ask in place or Playtest analysis) stop resending all ~75 editor MCP tool schemas on every iteration.

## Decision

- **Versioned `usage.yaml` ledger (`pkg/editor/agent_usage.go`)**: persist per-project usage totals, per-turn records (merged across iterations of a multi-round built-in run), per-thread totals, per-automation totals (including `todayDate`, `todayRuns`, and `queuedByCap`), and author-editable per-model USD per-million-token overrides (`prices`) in git-ignored `.nsgo/usage.yaml` (overrideable via `Editor.UsagePath`). `ParseUsageFile` enforces `version: 1`, `KnownFields(true)`, and non-negative finite amounts; `EncodeUsageFile` emits canonical deterministic YAML prefixed with `UsageSchemaComment` (`https://nsgo.games/schemas/usage.v1.json`) for lossless round-trip. Both `.nsgo/usage.yaml` and explicit `Editor.UsagePath` are protected under `YouOnlyUsage`, and `SetModelPrice` / `ResetModelPrices` refuse agent actors (`ErrAgentSettingsYouOnly`).
- **Dual weekly sync with `editor.yaml`**: `recordTurnUsageEvent` updates both `.nsgo/usage.yaml` and `editor.yaml`'s weekly counters (`RecordAgentSpend`) and refreshes `AgentStatusLimitReached`, keeping cross-project weekly caps consistent with [Agent spend counters and caps in editor.yaml](2026-11-28-agent-spend-caps.md).
- **Person-only caps and automation enforcement**: `AgentSettings` adds `automationDailyRunLimit` beside `weeklySpendLimitUSD`, `requestSpendLimitUSD`, and `toolCallLimit` (schema `editor-settings.v1.json` updated). `AgentCapReached()` combines `AgentWeeklyLimitReached()` and `AgentSpendCapReached()`. `startAutomationTask` checks weekly request, weekly spend, and per-automation daily run caps before starting; at any cap it queues the automation in `e.agent.queued`, increments `queuedByCap` in `usage.yaml`, updates status, and does not invoke the runner. Allowed automation runs increment `WeeklyRequests`, daily counts, and token/cost totals. `requestSpendLimitUSD` is passed to Claude Code as `--max-budget-usd` and enforced between iterations in the built-in runner alongside `toolCallLimit`.
- **Prompt caching and task-aware tool trimming (`internal/modelclient/client.go`, `pkg/editor/agent_builtin.go`)**: `modelclient.AnthropicRequest` accepts `SystemBlocks` (`AnthropicSystemBlock` with `cache_control`) while keeping `System` string compatibility for `tools/agenteval`. The built-in Anthropic runner marks the system prompt block and the last deterministically sorted tool definition with `cache_control: {type: "ephemeral"}`, and both Anthropic and OpenAI built-in loops filter tool schemas through `filterToolSpecsForTask` (enforcing `IsMCPToolEnabled` and task-kind allowlists for known built-in editor tools while preserving custom non-built-in tools).
- **UI surfaces**: Settings › Usage and privacy adds a Weekly spend card with progress bar and input/cached/output token breakdown, person-only cap controls, and an editable model price table; thread switcher rows render per-thread spend/token summaries (`AgentThreadListItem.UsageMeta`); Settings › Automations rows render per-automation spend/token totals and cap-queued counts; the Agent composer displays a non-blocking warning (`ComposerLargeRequestWarning`) before unusually large requests.

## Alternatives considered

- **Storing per-turn, per-thread, and per-automation ledgers inside `editor.yaml`**: rejected because `editor.yaml` is global per-computer configuration shared across projects, whereas threads and automations belong to the open project under git-ignored `.nsgo/`; keeping the detailed ledger and project-scoped price overrides in `.nsgo/usage.yaml` avoids bloating `editor.yaml` and matches `.nsgo/threads/` and `.nsgo/automations-state.yaml`.
- **Hardcoding per-model prices with no user override**: rejected because model pricing changes frequently and authors using custom gateways or local endpoints (#1747) need editable rates in plain-text YAML.
- **Trimming custom/plugin MCP tools on non-default tasks**: rejected because external/test tools registered on `AgentToolExecutor` have unknown semantics; only the known built-in editor tool catalog is filtered per `AgentTaskKind`, while all tools still obey `IsMCPToolEnabled`.

## Consequences

- **Benefits**: authors see real token and dollar spend per turn, thread, automation, and week, can cap weekly/request spend, tool calls, and daily automation runs, benefit from Anthropic prompt caching and smaller task-specific tool lists, and cannot have runaway automations bypass weekly limits.
- **Costs**: adds a new schema (`usage.v1.json`) and an optional field (`automationDailyRunLimit`) in `editor-settings.v1.json`; per-model prices are estimates unless the provider returns `total_cost_usd` (as Claude Code does).

## Verification

- `go tool nsgo check ./internal/modelclient` and `go tool nsgo test ./internal/modelclient`: Anthropic `cache_control` JSON encoding and cached-token response decoding for Anthropic and OpenAI.
- `GOFLAGS=-race go tool nsgo test ./pkg/editor -run 'TestAgent|TestAutomation|TestUsage|TestLocale|TestEditorChinese|TestSettings'`: multi-iteration built-in run with cached tokens and cost estimation, cache markers on request payloads, tool trimming by enabled set and task kind, per-request spend/tool-call caps, Claude Code `--max-budget-usd` and `total_cost_usd` parsing, Codex `cached_input_tokens` parsing, automation queueing and recording at weekly/spend/daily caps, `usage.yaml` conformance/round-trip/price overrides, UI totals, and zero English labels on Chinese screens.
- `go tool nsgo test -target macos -run TestSettingsAgentPagesMacOSScreenshots ./pkg/editor`: before and after native macOS screenshots of Settings › Usage and privacy.
- `go tool nsgo test ./internal/repocheck`, `go run ./tools/gameschema -check`, `go run ./tools/changelog check`, and `bun run verify-notes`.
