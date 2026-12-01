# Agent Note: send change notices once per tool call

Status: implemented

## Problem

The [merge train repairs](2026-11-30-editormcp-merge-train-repairs.md) made the change stream hold an agent's notices until the outermost agent call on the editor's goroutine ends. A tool call is not one editor call: `scene_edit` reaches the editor through `Server.Editor` for its permission and live step checks, its checkpoint turn, its edit, its reply and the save warning, and each of those runs ended by waking the notice sender. When the sender drained the queue between two of them, the subscriber received the selection twice from one `scene_edit`, the second at a later revision. `TestChangeStream` failed this way on Linux CI after the repair, about once in several runs on a loaded runner, with an extra `editor://selection` notice by the agent where it expected the person's.

## Decision

`callWithSessionManaged` marks the context of the outermost tool call with a `toolCall`. `asAgent` takes the context of its run and does not wake the sender when that context belongs to a tool call still running; `endToolCall` wakes it when the call returns. A tool another tool calls shares the outer call's mark, so only the outermost call sends. A run that outlives its call with the call's context, such as work the call started, sees the call as ended and wakes the sender itself. On the editor's goroutine, a tool call nested in an agent run leaves the notices to that run, as nested agent runs already did. The person's changes still wake the sender at once.

## Alternatives considered

- Count running tool calls on the server and wake the sender only at zero. Concurrent sessions would then hold each other's notices, and a direct `Server.Editor` call by the host would wait for an unrelated tool call to end.
- Make `scene_edit` reach the editor once. The other runs belong to the shared tool-call path (permissions, live steps, checkpoints, save warnings), so every tool would still send intermediate notices.
- Let the test drain extra agent notices. The merge train note already rejected this: it accepts notices for states no client can read any more.

## Consequences

A subscriber hears once per resource per tool call, with the revision after the call. Notices an agent's tool call causes arrive when the call returns, so a call that waits, such as one waiting for the person to answer a permission ask, sends its earlier changes when it ends or when the person changes something. `TestChangeStreamSendsOneNoticePerToolCall` holds a tool between two editor runs and fails if a notice arrives in between.
