# Agent Note: Pin selected objects on automation turns

Status: implemented

## Problem

Agent panel requests and ordinary background tasks record the selected objects when they start, but automation turns were created by hand and skipped selection capture. An automation launched while an object was selected therefore showed no selection chip and an id-less MCP edit could not use the object that triggered the run.

## Decision

Automation runs capture the current scene selection when their `AgentTurn` is created. The matching running `TaskSourceAutomation` entry receives the same IDs, names, and primary selection so the Agent panel turn and task row describe one edit target. The existing empty-selection and different-scene rules remain in force.

The capture is performed at automation start and passed through the existing task fields. It does not infer a target later from the live selection, so selecting another object while the run is active cannot redirect its edits.

## Alternatives considered

Keeping automation turns unpinned would preserve the old implementation but would leave automation runs inconsistent with panel and background requests. Looking up the live selection when an MCP call arrives would make the target change during a run, so it was rejected.

## Consequences

Automation turns now expose stable selection IDs and names through the Agent panel, task list, and turn context, and id-less tools can resolve the selected target through the existing pin mechanism. Older persisted tasks without selection fields remain unpinned. The automation start path and task model now share one captured context, which requires regression coverage for both records.
