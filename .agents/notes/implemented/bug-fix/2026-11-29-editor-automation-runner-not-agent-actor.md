# Agent Note: An automation's runner does not hold the agent actor, and the editormcp fixture runs no automations

Status: implemented

## Problem

The race detector job failed on main in `pkg/editor/editormcp` (`TestTileMCPPaintEraseAutotileAndReviewFlow`, `TestTurnAcrossTwoScenesRevertOneKeepUndoRedo`, `TestWorkingTurnUndoOnlyPersonEditAndStoppedTurnPending`), and `TestMCPGameDeleteFileProposesAndKeepAllLeavesFile` failed on `ConfirmProposedDeletion` with `ErrAutomationYouOnly`. Two defects combined:

1. `startAutomationTask` wrapped the background `runner.Run` in `WithAgentActor`. `agentActorDepth` is one counter for the whole editor and is not tied to a goroutine, so for as long as an automation ran, every You-only call the person made (keeping a review, confirming a proposed deletion, changing automation settings, allowing a project's automations) was refused as if the agent had made it. [Task decisions are person-only](2026-11-28-editor-task-decisions-person-only.md) had already worked around this for task keeps, dismissals and permission answers by keying them on `AgentMutating()`; every other You-only check stayed exposed.
2. The projects the editormcp tests open had no `automations.yaml`, so it ran `DefaultAutomations`, whose `review-brief` (review kept) and `level-check` (file changed) starters are enabled. The test MCP client counts as a connected agent, so `automationRunner` fell back to the local CLI runner: each test that kept a review or saved launched `claude --print …` (or `codex exec`) in the background. On CI the binary is missing, the run fails at once, and its `FailTask` / `finishAutomationRun` callback runs on the headless drain goroutine while the test goroutine calls `Undo`, `KeepAgentTurn` or `SaveAll` directly, which the [headless threading contract](../architecture/2026-11-28-editor-headless-threading.md) allows only when no background work is pending. On a developer's machine it ran a real agent against the temporary project, and the process outlived the test.

## Decision

- `startAutomationTask` calls `runner.Run` directly. Runners reach the editor only through MCP tool calls (the CLI runner through the project's MCP server, the built-in runner through `Editor.AgentTools`), and each tool call runs on the editor's goroutine under `editormcp.Server.asAgent`, which sets `WithAgentActor` and `RunAsAgent` for that call alone. The You-only refusals for an automation's edits still hold, and the person's calls during a run are the person's.
- `ApplySettings` refuses both `RunAsAgent` and direct `WithAgentActor` calls. With the actor marker scoped to individual calls, an unrelated automation has no bearing on whether a caller may apply settings.
- `Editor.Close` stops running automations (`stopAutomationRunsAndScheduler`), as it already stops background tasks, so a closed editor leaves no agent process behind.
- Every project the editormcp tests open carries `automations.yaml` with `version: 1` and no rules (`writeNoAutomations` in `pkg/editor/editormcp/fixture_test.go`, called by `writeProject` and before each other `OpenProject` there). Tests that exercise automations configure their own rules and runner.
- In-process test runners in `pkg/editor` reach the editor the way a tool call does (`asAutomationAgent` in `automations_test.go`: `RunHeadless` + `WithAgentActor` + `RunAsAgent`), instead of calling the editor from the runner goroutine.

## Alternatives considered

- **Lock inside the editor so direct calls from the test goroutine are safe** — would let tests ignore background work, but the headless threading note already rejects a mutex in every exported method (reentrant calls deadlock, exported fields are read without methods). The race is in the test calling a scope-less editor while it does not own it.
- **Wrap the tests' direct calls in `RunHeadless`** — fixes the races, but the tests would still start a real agent CLI on every developer machine, and the automation would still turn the person's calls into the agent's for the length of its run.
- **Key every You-only check on `AgentMutating()`, as task decisions do** — would fix the person's calls one check at a time across about 40 call sites, while keeping a flag that means nothing for a runner on another goroutine. Removing the wrapper fixes all of them at the source.
- **Keep the automation count exception in `ApplySettings`**. It accommodated a background runner that held the actor marker. With that wrapper removed, the exception lets a direct agent actor apply settings while an unrelated automation runs.

## Consequences

- **Benefits**: the person's You-only actions work while an automation runs; `go tool nsgo test ./pkg/editor/...` starts no agent CLI; the editormcp tests have no background work, so their direct editor calls are race-free.
- **Costs and known limits**: an in-process `AgentRunner` that calls editor methods directly from its goroutine is no longer marked as the agent; such a runner already broke the threading contract, and must go through MCP tool calls (or `RunHeadless` + `WithAgentActor` in tests). A project without `automations.yaml` still runs the enabled starter automations with the local CLI whenever an agent is connected; that is the product default and unchanged here.

## Verification

- `TestAutomationsSaveLevelStartsTaskWithCheckpointFirstAndReadyToReview` checks that `AgentActorActive()` is false on the runner's goroutine and that the runner's tool-call path is still refused You-only actions; `TestTaskDecisionsStayThePersonsWhileAutomationRuns` changes a You-only automation setting as the person while an automation waits at an Ask step.
- While the automation waits, `TestTaskDecisionsStayThePersonsWhileAutomationRuns` also applies the settings snapshot as the person and checks that the same call under `WithAgentActor` returns `ErrAgentSettingsYouOnly`.
- `go tool nsgo test ./pkg/editor/editormcp/ -- -race -count=5 -run 'TestTileMCPPaintEraseAutotileAndReviewFlow|TestTurnAcrossTwoScenesRevertOneKeepUndoRedo|TestWorkingTurnUndoOnlyPersonEditAndStoppedTurnPending|TestMCPGameDeleteFileProposesAndKeepAllLeavesFile'` passes, and a `claude` shim first on `PATH` records no invocation.
