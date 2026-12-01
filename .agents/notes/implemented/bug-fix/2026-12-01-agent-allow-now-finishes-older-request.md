# Agent Note: An Allow now step finishes in the request that holds it

Status: implemented

## Problem

Clicking "Allow now" on a denied step runs the tool on its own goroutine (`attachSafeAllowNow` in `pkg/editor/editormcp/agent_live.go`), and the run ends by calling `Editor.FinishAgentToolStep`. `AttachDeniedStepAllowNow` and `AllowDeniedStepNow` in `pkg/editor/agent_live_steps.go` find the step in any turn, but `FinishAgentToolStep` looked only in the latest turn. When the person clicked "Allow now" on a step of a finished request and started a new request before the allowed run ended, the run's result was dropped and the old step stayed "running" forever. It surfaced while fixing a flake in `TestScriptedMCPClientLiveStepsAskAllowOnceAndDeny` (43efbed6a), whose next request used to overlap the allowed run.

## Decision

`FinishAgentToolStep` finds the turn holding the step through `agentTurnWithStepPtr`, which searches every turn newest first, the same order the two Allow now lookups use. Step IDs come from the editor-wide `liveStepSeq`, so an ID names one step across all turns and the search cannot finish the wrong one. `TestAllowNowStepFinishesAfterNewRequestStarts` in `pkg/editor/editormcp/agent_live_steps_test.go` holds the allowed playtest open until a new request has started, then releases it and asserts the step ends done in the first request and does not appear in the new one; without the fix it times out with the step still running.

## Alternatives considered

- Stop or cancel an in-flight Allow now run when a new request starts: it would make the stuck row impossible, but it discards work the person explicitly approved in that older request.
- Pass the turn ID alongside the step ID into `FinishAgentToolStep`: it would make the lookup exact, but every caller would have to carry it, and the editor-wide step IDs already identify the step uniquely.

## Consequences

An Allow now run that outlives its request updates the older request's step to done or failed, and its review no longer shows a step stuck in progress. A finish for a step that no turn holds is now a no-op instead of still refreshing the activity line.
