# Agent Note: Agent panel, background task and automation turns pin the selection when they start

Status: implemented

## Problem

Since [the edit-target fix](../bug-fix/2026-11-28-editor-mcp-edit-target.md), an editor MCP edit tool called without `id` writes to the selection pinned by the open agent turn (`AgentTurnContext.SelectionIDs`, read through `Editor.OpenAgentTurnPin`), and is refused when the turn pinned none. Only the in-place `⌘L` composer recorded a selection (`submitAgentTurn` in `pkg/editor/ask_in_place.go`). Turns started from the Agent panel (`StartAgentRequest` in `pkg/editor/agent_live_steps.go`, `submitAgentTaskPromptInternal` in `pkg/editor/agent_builtin.go`) and from background tasks and automations (`launchDefaultTaskRunner` in `pkg/editor/tasks.go`) pinned nothing, so an agent in those turns that left out `id` was refused, although the person's request ("make this one faster") was about the selection at the moment it was sent (#1983).

## Decision

The Agent panel and default task runner populate `AgentTurn.Context` with `Editor.captureAgentTurnContext(scenePath)` (`pkg/editor/agent.go`). It records the scene path, the open scene's name, `SelectedIDs()` with the display names of `SelectedObjects()`, the active layer and the view mode. The Agent panel captures that context at send time. The default task runner initially captured it at launch. [Task selection at submission](2026-11-30-task-selection-at-submission-1983.md) supersedes the task's selection timing. A turn with an empty pin requires an explicit ID.

When `scenePath` names a scene other than the open one (`effectiveScenePath`), which a background task queued from another scene can do, only the scene path is recorded and no selection: the open scene's selection is not about the task's scene, and pinning its IDs would make an id-less edit hit a same-named object once that scene opens.

The capture deliberately leaves out the scene YAML and the viewport PNG that the `⌘L` turn carries: those turns already send the scene through `AgentRequest`, and a PNG per background turn would grow the retained turn history.

## Alternatives considered

- **Record the selection when a background task is queued**. This preserves the person's original intent. The initial change kept capture at launch because `AgentTask` had no selection fields and the runner also built its selection hint at launch. [Task selection at submission](2026-11-30-task-selection-at-submission-1983.md) updates that format and both consumers together.
- **Have the agent copy the selected ID out of the request text**: works without a pin, but relies on the agent copying it correctly and leaves the target invisible in the turn's context chips.

## Consequences

Selection changes stay free for the person while an agent works. `agent_turn_get` (`selectionIds`, `selectionNames`) and the Agent panel's selection chip (`agentTurnContextChips` in `pkg/editor/agent_ui.go`) show the pin. `TestAgentPanelTurnPinsTheSelectionItStartedWith` (`pkg/editor/editormcp/selection_target_test.go`) covers an Agent panel turn, and `TestCaptureAgentTurnContextSkipsTheSelectionOfAnotherScene` (`pkg/editor/agent_turn_context_test.go`) covers the scene guard.
