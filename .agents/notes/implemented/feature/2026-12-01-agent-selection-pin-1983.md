# Agent Note: Pin selected objects on automation turns and queued requests

Status: implemented

## Problem

Agent panel requests and ordinary background tasks recorded selected objects when submitted, but three gaps remained in #1983:
1. Automation runs created their `AgentTurn` and running `TaskSourceAutomation` row without wiring `req.TaskID` or `task.TurnID`, and `OpenAgentTurnPin("")` did not skip `Source == "automation"`. As a result, an automation's task-bound MCP session could not resolve its own pin, a concurrent background automation could hijack a foreground panel turn's untethered pin, and a file-change trigger for another `.scene.yaml` file could pin the open scene's selection.
2. Requests queued while offline (`QueueAgentRequest`) or at a spend/weekly/daily cap (`AgentQueuedRequest`) dropped the selection active when they were queued and re-captured whatever happened to be selected later when **Send** (`SendQueuedAgentRequest`) ran.
3. In-memory scenes with `e.ScenePath == ""` (or projects opened via `OpenProject` where only `e.FilePath` was populated) could mismatch `captureAgentTurnContext` / `OpenAgentTurnPin` against `e.Doc.Name` or `e.effectiveScenePath()`.

## Decision

1. **Automation task/turn isolation**: `startAutomationTaskWithPin` captures one `agentSelectionPin` for the target scene (`automationTargetScenePath` uses the triggered `.scene.yaml` path when a file trigger names a scene, falling back to `e.effectiveScenePath()` otherwise), propagates `req.TaskID = turnID`, and registers the matching `TaskSourceAutomation` row with `task.TurnID = turnID` and the same cloned pin. `OpenAgentTurnPin(taskID)` resolves background tasks and automations by `taskID`, while `OpenAgentTurnPin("")` skips `External`, `Source == "task"`, and `Source == "automation"` so background work never redirects a foreground turn.
2. **Queued request pins**: `AgentQueuedRequest` records `ScenePath`, `SelectionIDs`, `SelectionNames`, `PrimarySelectionID`, and an internal `pinCaptured` marker when queued offline or at a cap. `AgentQueuedRequests()` deep-clones the slice fields. `SendQueuedAgentRequest` dispatches the queued prompt or automation with that captured pin (including preserving an empty pin if nothing was selected at queue time), and `agentQueuedRequestsView` / `agentOfflineAndQueueSection` render the same `agentSelectionChip` while queued. `RetryAgentTurn` and `SwitchAgentTurnToAlternative` also preserve the original turn's pin.
3. **Open-scene path matching**: `isOpenScenePath` matches `e.effectiveScenePath()` when non-empty and falls back to `e.Doc.Name` for unsaved in-memory scenes, keeping `SubmitTask`, `captureAgentTurnContext`, and `OpenAgentTurnPin` consistent across `OpenProject` and unsaved scenes.

## Alternatives considered

- **Resolve automation pins via `OpenAgentTurnPin("")` without binding `req.TaskID`/`task.TurnID`**: rejected because concurrent foreground panel turns and background automations would collide on the latest turn, and task-scoped MCP sessions (`NSGO_EDITOR_TASK_ID`) would fail to resolve their own automation pin.
- **Re-capture live selection when sending a queued request**: rejected because the person's prompt ("make this one faster") refers to what was selected when they queued it, not what they clicked while offline or waiting on a cap.

## Consequences

- **Benefits**: Every turn source (`⌘L`, Agent panel, offline/cap queue, background task, automation) now captures, displays, isolates, and enforces its pinned selection uniformly; id-less MCP edits from automations and queued requests hit the intended object even after live selection changes, and empty-selection or other-scene runs stay refused.
- **Costs**: Adding slice fields (`SelectionIDs`, `SelectionNames`) to `AgentQueuedRequest` makes that Experimental struct non-comparable, requiring deep clones in `AgentQueuedRequests()` and a `### Changed` changelog bullet naming `` `editor` ``. Older persisted tasks without selection fields remain unpinned.
