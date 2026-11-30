# Agent Note: Entity component change journal

Status: implemented

## Problem

Component stores exposed values but did not tell systems which values were added, changed through pointers, or removed since an observation point.

## Decision

`World` keeps a monotonic change tick and an ordered journal keyed by component type and entity. `Set`, `Mut`, `MarkChanged` and `Remove` record changes. `AddedSince`, `ChangedSince`, `RemovedSince` and `EachChange` expose deterministic callbacks without changing existing `Each*` queries. `World.ChangeTick` advances the clock when it hands out an observation point, and `Scheduler.Step` advances it before each system, so a change recorded after a tick was taken always carries a later tick; neither `Clear` nor `Reset` moves the clock back, or a reader holding an older tick would miss the changes that follow. The merge of this branch first dropped the `Step` increment while `ChangeTick` only read the clock, which froze it at 1 after the first change and made every later `ChangedSince` empty; `TestChangeTickOrdersLaterChangesAfterIt` and `TestChangeJournalSystemSeesLaterStepsChangesOnce` cover it.

## Alternatives considered

Per-system dirty flags would duplicate state and miss writes through pointers. A global callback registry would make observers order-dependent and harder to replay. The journal keeps one source of truth and lets each reader retain its own tick.

## Consequences

Systems can process incremental component work and removals while existing callers remain compatible. The current slice leaves scheduler-owned per-system cursors, snapshot change state and system-set integration for follow-up work. The journal is retained until the world is cleared or reset.
