### Changed

- `editor`: wire automation runs to their task-scoped `OpenAgentTurnPin` session (`req.TaskID` / `task.TurnID`), isolate foreground turns from background automations, skip open-scene pins for other-scene file triggers, and preserve pinned selections (with selection chips) on `AgentQueuedRequest` items queued offline or at a cap (#1983).
