# Agent Note: repair editor MCP behavior after the merge train

Status: implemented

## Problem

The 2026-11-30 merge train, which landed dozens of pull requests on main without CI, left the editor and its MCP layer inconsistent in three places. `scene_edit` with `set` refused an instanced or inherited object such as `slime_1/body`, although its own precheck, `move`, the editor's setters and the receipts #1934 added all handle overrides: `setObjectFields` refetched the object before each step with `Editor.FindObject`, which only searches the open scene's own document. And since #1929 put each object's edit capabilities in the selection resource, one agent edit that adds and selects an object changes the selection twice inside one editor call (held by the agent's step, then released), and the change stream sent both as separate notices whenever the sender goroutine drained the first before the second was queued. #1929 also made the scene tree's context menu and the inspector disable every edit of a locked object, through the same `ObjectEditability.Reason` it reports to MCP, although `SetObjectLocked` documents that a lock only guards the object in the viewports and a locked object can still be edited from the scene tree and the inspector.

## Decision

`setObjectFields` refetches the object with `Editor.FindResolvedObject`, the lookup the rest of `scene_edit` uses, so a `set` on an instanced or inherited object reaches the editor's setters, which record it in the overrides. The change stream keeps queueing a notice per resource on every editor change, but while an agent call runs on the editor's goroutine it does not wake the sender; `asAgent` wakes it when the outermost call ends. A burst inside one agent call therefore sends one notice per resource with the latest revision, as `queue` already promised. The context menu and the inspector disable edits by `ObjectEditability.EditorReason`, which is `Reason` without the lock; MCP keeps reporting the lock as a reason, as #1929 tests.

## Alternatives considered

- Make the change-stream test drain extra agent notices. That accepts notices for states no client can read any more and leaves the coalescing promise depending on goroutine timing.
- Drop the capabilities from the selection notice comparison. The capabilities are part of what `selection_get` and the resource report, so a real change to them must still notify.
- Refuse `set` on foreign objects to match the `editable` capabilities #1929 reports for them. That would remove the override editing #1934 documents and tests; the capability report for foreign objects is left as #1929 wrote it.

## Consequences

Agents can set fields on instanced and inherited objects through `scene_edit`, and the receipt names the overrides entry. Resource notices caused by an agent call arrive after the call's edits are complete; notices from the person's edits are sent at once as before. The person can again reparent, reorder and rename a locked object from the scene tree. The editor and MCP still share one helper, so a new read-only state added there reaches both.
