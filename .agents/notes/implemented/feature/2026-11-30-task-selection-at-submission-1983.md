# Agent Note: Background tasks preserve the selection at submission

Status: implemented

## Problem

The default task runner captured the selection at launch. A queued request like “move this object” could therefore target a later selection on the same scene. The task list also omitted the selection chip, so the person could see the request's text but had no way to check its target while it waited (#1983).

## Decision

`SubmitTask` captures the open scene's selection for a runnable task when its requested scene matches the open scene. The task stores the ordered IDs and names plus the primary ID in the optional version 1 YAML fields `selectionIds`, `selectionNames`, and `primarySelectionId`. An old task without those fields has an empty pin. These fields are local task metadata.

The runner copies the saved IDs and names into the task's `AgentTurn.Context` and builds its selection hint from the saved primary ID. The scene check in `OpenAgentTurnPin` still requires that the person open the original scene before an ID-less call can edit its pinned object. The task row uses the same selection chip as the Agent panel and can display the pin before a turn starts.

This supersedes the default task runner's launch-time capture in [Agent panel selection pins](2026-11-28-agent-selection-pins.md). The automation trigger entry points currently pass a file path, an export platform, or a clock time. They supply no object target for a pin.

## Alternatives considered

- **Keep capturing at launch**. This avoids extending the task format, but can redirect a queued edit when the person clicks another object.
- **Keep the pin only in memory**. This avoids new YAML fields, but loses the target when a queued task or its review is reloaded from the thread file.

## Consequences

Rows expose the target before the task starts and after a thread reload. Saving the pin adds up to three fields to tasks with a selection. Readers of older thread files continue to get an empty pin when it was never recorded.

## Verification

`TestTaskListShowsThePersistedSelectionPin` reloads a queued task and checks its chip. `TestQueuedTaskPinsTheSceneAndSelectionItWasSentWith` launches a queued task from another scene, verifies its runner still gets the original selection, and exercises the MCP refusal and edit when the original scene is reopened.
