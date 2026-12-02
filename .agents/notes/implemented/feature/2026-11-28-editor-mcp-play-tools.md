# Agent Note: Editor MCP live Play mode tools

Status: implemented

## Problem

Previously, the editor MCP server only let an agent inspect and step Play after a human froze a frame (`play_frozen_context`, `play_replay_step`), while `play_start`, `play_stop`, `play_step`, `play_input`, `play_state`, `play_frame`, and `output_read` existed only as unimplemented wire contracts. Issue #1743 requires wiring all seven live Play tools end-to-end with the in-process `mcp.Bridge`, staged-edit guards, human-priority input composition, Output panel cursor reads and panic reports, Play viewport frame capture with overlay support, and the `"agent playing"` indicator.

## Decision

1. **In-process Play bridge lifecycle (`pkg/editor/play_agent.go`, `pkg/editor/play.go`)**: Every live Play session created via `startPlaySession` now constructs a `playLoop` (`Paused` or running, even when running headlessly without a UI `core.Scope` if started paused) and an in-process `gamemcp.Bridge` (`initPlayBridge`), synchronized with the live `BuiltScene` objects and entities after every `runPlayStep` via `SyncPlayBridgeWorld`. `StartPlayAgent` configures paused start, optional deterministic seed override (restored cleanly on `stopInternal`), optional `.replay.yaml` playback, and marks `playAgentPlaying`.
2. **Staged-edit safety guard (`UnsavedStagedPlayBlockers`)**: `play_start` and `play_stop` both refuse when an active or retained agent turn has dirty/pending staged edits outside the active open scene (or when non-active open document tabs are dirty), because Play reads non-active scenes, prefabs, and assets from disk while incorporating live edits in `Editor.Doc`.
3. **Human-wins composite input (`compositePlayInput`)**: When playing live without a fixed replay, `playRolling` wraps `compositePlayInput{ed, agent}`, where `agent` is the `input.Actions` instance driven by `play_input` (`game_input_action` / `game_input_pointer`). Whenever `Editor.PlayInputSource` exhibits any active press, transition, non-zero axis, or non-zero vector, `compositePlayInput` gives the person exclusive priority for that step and resets the agent's held state so stale agent inputs do not bleed back.
4. **Registered `editormcp` tools and privacy/permissions (`pkg/editor/editormcp/play_live.go`, `privacy.go`, `play_api.go`)**:
   - `play_start`, `play_stop`, `play_step` (`1..3600` steps via `game_loop_step`), and `play_input` (`press`, `release`, `tap`, `axis` in `[-1, 1]`, `pointer` in `game` or `world` space) run under `editor.PermissionActionRun` targeting `editor.PermissionRunPlaytests`.
   - `play_state` (reusing `game_entities_list` filters plus `game_loop_status`), `play_frame` (supporting 2D `viewport_overlays` via `DrawViewportWithOverlays` and gated by `PrivacyViewportImages`), and `output_read` (cursor-paginated `Editor.OutputRead` with `all`/`info`/`error` filtering and the latest `PanicReport`) run as `ActionRead`. All seven tools respect `PrivacySceneAndData`.
5. **Play-mode `"agent playing"` status dot (`agent_notifications.go`, `play_marks_ui.go`, `agent_ui.go`, `locales/*.yaml`)**: When `PlayAgentPlaying()` is true and no higher-urgency background task (`Failed`, `Waiting`, `ReadyToReview`) demands attention, `PlayTaskDot()` reports `Visible: true`, `UrgentState: TaskRunning`, and `"agent playing"` (`agent.playDot.agentPlaying`), while `AgentStatusChipView` and the Play inspector tab chip reflect the same live state.

## Alternatives considered

- **Requiring an OS window / `core.Scope` even for paused Play**: Rejected because headless MCP tests and scripted `play_start(paused: true)` workflows only need `playLoop.StepNow` and software PNG capture; `paused: false` still cleanly validates `Editor.HasScope()`.
- **Routing Play edits directly onto staged files in memory during `StartPlayAgent`**: Rejected because `BuiltScene` resolves transitive prefabs, tilesets, animations, and other scenes via `Resolver`; refusing `play_start` and `play_stop` when non-active staged edits exist makes the boundary explicit and avoids corrupting turn attribution.
- **Letting agent and person inputs OR together per action**: Rejected because partial blending creates confusing fight-for-control behavior; resetting `agent` when `PlayInputSource` activates guarantees person-wins semantics.

## Consequences

- Agents connected over `editormcp` can run complete closed-loop playtests (start paused/live, inject actions/axes/pointers, step, inspect entity state & loop timing, capture overlaid frames, inspect logs/panics, and stop without mutating the open scene).
- Human Play input and unsaved multi-file turn state remain protected by construction, and Play-mode telemetry stays aligned across the corner dot, Agent chip, and Inspector tab.
