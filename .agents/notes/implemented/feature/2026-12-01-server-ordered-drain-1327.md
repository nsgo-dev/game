# Agent Note: Ordered server drain on shutdown

Status: implemented

## Problem

On `SIGTERM`, a dedicated server previously only canceled `Runner.Run`'s context, letting in-flight ticks finish and calling `OnStop`. `/readyz` stayed `200` unless the game wired its own readiness flag, `WebSocketServer` and `UDPServer` kept admitting new handshakes until `Close`, nothing waited for active rooms to finish or notified connected players within a bounded deadline, and connected peers were dropped without a shutdown kick reason. Every game deploying on Kubernetes or behind a load balancer would otherwise re-implement the same shutdown sequence inconsistently (#1327).

## Decision

Add `gameserver.Drain` in `pkg/online/gameserver/drain.go`, `Health.SetDraining` in `pkg/online/gameserver/health.go`, and `SetDraining(reason, retryAfter)` across `netplay`'s server transports (`WebSocketServer`, `UDPServer`, `WebTransportServer`), and wire `Drain` into `examples/dedicatedserver` with two-signal handling.

### Shutdown step order

`Drain.Run(ctx, cancelRunner)` **must** execute these seven steps in strict order and invoke `OnStep(step, took, err)` after each:

1. `DrainStepNotReady` — calls `Health.SetDraining(true)` so `/readyz` returns `503` (overriding a nil or true `Health.Ready`) while `/healthz` stays `200`. This **must** happen before refusing new handshakes so load balancers and Kubernetes endpoints begin removing the instance immediately.
2. `DrainStepRefuseSessions` — calls `SetDraining("draining", remaining)` on each non-nil `DrainTransport`. New handshakes (including any still waiting in off-lock `Auth.Verify`/`VerifyHello`/`Identify`) are refused via [handshake v2](../architecture/2026-11-30-handshake-v2-1323.md) with `netplay.RejectMaintenance`, reason `"draining"`, and `RetryAfter` set to the remaining drain budget. Already-connected peers keep exchanging packets, and dropped peers inside `Auth.GracePeriod` may still resume so transient drops do not abort draining matches.
3. `DrainStepNotice` — calls `Notice(remaining)` unless `ctx` is already canceled, so the game can warn connected peers before waiting.
4. `DrainStepWaitRooms` — waits until every room in `Rooms` is either empty (`Members == 0`) or ended (`RoomEnded`), waking without polling via a leaf-locked broadcast channel (`Rooms.stateMu`/`stateCh`) notified by `Room.End` and `Rooms.LeaveWithReason` when a room empties. Returns `nil` when clear, `context.DeadlineExceeded` at the deadline, or `ctx.Err()` on short-circuit.
5. `DrainStepCancelRunner` — calls `cancelRunner`. Callers wrap `cancel()` with waiting for `Runner.Run` to return so in-flight ticks, pending async jobs (`Match.PendingTimeout`), and `OnStop` (including state flushes) finish while transports are still open.
6. `DrainStepKickPeers` — kicks every remaining connected peer on every transport with reason `"shutdown"` using [server-side kick](2026-11-28-server-kick.md), ignoring `netplay.ErrUnknownPeer` when a peer disconnects concurrently.
7. `DrainStepCloseTransports` — closes every transport. `WebSocketServer.Close` tracks kicked connections still flushing (`flushing`) alongside active sessions so queued frames and the `wsCloseKicked` (`"shutdown"`) close frame finish writing (up to `wsCloseFlushTimeout`, 1s) before `Close` returns.

### Deadline and short-circuit semantics

- `Drain.Deadline` (`DefaultDrainDeadline`, 30s when zero or negative) bounds the wait from the start of `Drain.Run`, not just step 4: time spent in `Notice` or earlier steps comes out of the remaining budget for `DrainStepWaitRooms`.
- Steps 5 through 7 (`DrainStepCancelRunner`, `DrainStepKickPeers`, `DrainStepCloseTransports`) **always** run even when step 4 hits `Deadline` or `ctx` is canceled, so `OnStop` flushes state, peers receive a `"shutdown"` kick, and sockets do not leak.
- Canceling `ctx` (wired to a second `SIGINT`/`SIGTERM` in `examples/dedicatedserver`) short-circuits `DrainStepWaitRooms` (and skips `Notice` if canceled before step 3) and jumps straight to steps 5–7.
- Because `Drain.Deadline` covers steps 1–4 and steps 5–7 add `Match.PendingTimeout`, `OnStop`, and up to 1s of WebSocket close-frame flushing, Kubernetes `terminationGracePeriodSeconds` must exceed `Drain.Deadline` plus that shutdown tail, and the health HTTP server must stay open until `Drain.Run` returns.

## Alternatives considered

- **Reuse `WebSocketServer.StopAccepting` instead of adding `SetDraining`** — `StopAccepting` (from [inherited WebSocket listener](2026-11-28-netplay-inherited-listener.md)) closes the TCP listener for process-handoff restarts, which gives standalone clients a raw TCP refusal instead of a structured `RejectMaintenance` with `RetryAfter`, and cannot work on `UDPServer` without cutting off connected peers on the same socket. Rejected in favor of `SetDraining` on `sessionTable` across all three server transports while keeping `StopAccepting` for socket-handoff restarts.
- **Poll `Rooms.List()` on a fixed ticker inside `DrainStepWaitRooms`** — Simpler without touching `Rooms`, but adds wakeup latency, wastes timer cycles in `testing/synctest` fake-clock bubbles, and makes `OnStep` durations jitter by up to one poll interval. Rejected in favor of a leaf-locked `stateCh` broadcast channel closed on `Room.End` and emptying `Rooms.LeaveWithReason`.
- **Swallow `context.DeadlineExceeded` / `context.Canceled` from `Drain.Run`** — Would hide whether rooms drained cleanly or were cut off by deadline or a second signal. Rejected: `Drain.Run` returns joined step errors (deduplicating `ctx.Err()`) so callers can branch with `errors.Is`, while `examples/dedicatedserver` logs them and exits 0 after bounded shutdown.
- **Refuse grace-period resumes during drain** — Would prevent any handshake at all during drain, but a player in a draining match who hits a 1-second mobile network blip would be locked out of finishing their match even though the server is waiting for that room to end. Rejected in favor of allowing valid-secret resumes while refusing all new sessions.

## Consequences

- **Benefits**: Dedicated servers get a single, deterministic, fake-clock-tested shutdown contract with structured `RejectMaintenance("draining", retryAfter)` handshakes, `KickError("shutdown")` disconnects, exact per-step timing via `OnStep`, and safe two-signal force-stop behavior.
- **Costs and known limits**: `Drain` does not own the health HTTP server's `Close()` or external resources such as `audit.Log.Close()`; callers close those after `Drain.Run` returns so `/readyz` stays `503` and audit records from shutdown kicks are captured. `Drain.Deadline` does not preempt a slow `cancelRunner` / `OnStop` callback — bounding `OnStop` and async jobs remains the responsibility of `Match.PendingTimeout` and the caller's `OnStop` implementation.
