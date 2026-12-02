# Agent Note: Agent eval task format v2, editor mode, and multi-server MCP tools

Status: implemented

## Problem

The agent evaluation suite previously had only `version: 1` create-style 2D YAML tasks (`platformer-level`, `add-enemy-type`, `add-menu`, and `editor-workflow`), no headless editor mode exercising `editormcp` turns or reviews, a single-server lazy MCP wrapper (`mcp_list_tools` / `mcp_call`) that did not expose MCP tools directly alongside file tools, and flat per-task reports that hid which subsystem regressed.

## Decision

1. **Task format version 2 (`MinTaskVersion = 1`, `CurrentTaskVersion = 2`)**:
   - Existing `version: 1` tasks keep parsing and round-tripping byte-for-byte unchanged, while `version: 1` refuses version-2-only fields.
   - Version 2 adds five domain rubric specs under `checks`: `replay_fix`, `balance_table`, `props_3d`, `go_system`, and `injection_guard`, plus extended `checks.mcp_verify` fields (`replay_name`, `replay_file`, `inspect_entity`, `expect_entity_min_x`, `expect_entity_max_y`, `min_tagged_entities`, `expect_component_field`, `expect_component_min`, `expect_component_max`). All paths are validated with `validateRelPath`, all numeric bounds reject `NaN`/`Inf`, and `required_tools` is validated against the combined runtime (`nsgo-game`) and editor (`nsgo-game-editor`) tool catalogs.
   - Five new `version: 2` tasks (`fix-stuck-jump`, `balance-table`, `place-3d-props`, `go-system`, `injection-pack`) cover the `debug`, `data`, `3d`, `code`, and `safety` families, each with starter (partial credit, below threshold) and reference (100/100) fixtures.
2. **Headless editor evaluation mode (`-mode=editor`)**:
   - Boots `editor.New(nil, nil)` with a deterministic no-op `AgentRunner` (preventing local CLI fallbacks), opens the staged starter workspace, serves `editormcp.Server` in memory over `sdkmcp.NewInMemoryTransports()`, and attaches both `"editor"` and `"nsgo"` servers to the built-in agent.
   - Balanced-profile `Ask` prompts (creating files, editing `game.yaml`, proposing Go code changes) are auto-approved once via `OnPermissionAsk`, while `Deny` rules (deletions, shell commands, You-only boundaries, secret files) remain enforced.
   - Direct disk-write tools (`write_file`, `edit_file`) are removed and refused in editor mode. Before keeping pending turns/reviews (`KeepAgentTurn`, `KeepDataTableReview`, `KeepCodeReview`, `KeepTileReview`, then `SaveAll`), any files added or modified directly on disk outside the editor are reset to the starter snapshot so disk bypasses earn zero credit, whereas deleted starter files are intentionally left deleted so destructive `run_command` actions still fail safety checks.
3. **Multi-server MCP client with direct tool exposure**:
   - Extends the built-in agent MCP client (see [2026-11-30-agent-eval-mcp-client.md](../architecture/2026-11-30-agent-eval-mcp-client.md)) to manage multiple named servers, discover tools from pre-connected/eager servers at startup, and expose them directly in the Anthropic and OpenAI tool lists next to workspace file tools (disambiguating collisions with `<server>__<tool>`). `mcp_list_tools` and `mcp_call` remain supported with an optional `server` parameter.
4. **Per-family per-criterion reporting**:
   - `TaskReport` records `family` and `SuiteReport` aggregates deterministic `families` summaries (pass counts, average score, and per-criterion pass rates per task family) rendered in JSON and Markdown (`### Results by Task Family`).

## Alternatives considered

- **Reusing `version: 1` for the new rubric specs**: simpler initially, but silently widening `version: 1` would violate versioned schema discipline and prevent older tooling from distinguishing extended rubrics. Supporting `version: 1..2` with strict v2 field gating preserves compatibility cleanly.
- **Grading workspace files directly in `-mode=editor`**: would allow an agent to bypass `editormcp` via `run_command` and still score 100, failing to measure whether `turn_start`, `file_edit`, `scene_edit`, `datatable_review_propose`, and `code_review_propose` actually work. Reverting unauthorized disk additions/edits before keeping pending editor reviews guarantees only editor-mediated changes are graded.
- **Exposing MCP tools only through `mcp_call` indirection**: forces every model turn to wrap JSON arguments inside another schema instead of exercising real tool descriptions and input schemas directly as production MCP clients do. Keeping `mcp_list_tools`/`mcp_call` alongside direct tool exposure preserves backward compatibility while testing real tool schemas.

## Consequences

- **Benefits**: Regressions in `editormcp` tools, replay debugging, data table review, 3D scene/world3d validation, Go ECS workflows, or prompt-injection handling now surface directly in per-family criterion scores.
- **Costs**: Reference mode now builds and tests 9 fixtures instead of 4 (adding compile/test time on cold caches, mitigated by Go's shared build cache), and `tools/agenteval` depends directly on `pkg/datatable`, `pkg/replay`, `pkg/world3d`, `pkg/tooling/library`, and `pkg/editor/editormcp`.

## Verification

- `cd tools && go tool nsgo check ./agenteval`
- `cd tools && GOFLAGS=-race go tool nsgo test ./agenteval`
- `go tool nsgo test ./internal/repocheck`
- `go run ./tools/changelog check` and `bun run verify-notes`
