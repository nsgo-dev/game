# Agent Note: Sliding-window load shedding, readiness hysteresis and handshake busy refusals

Status: implemented

## Problem

[Refuse new admissions when capacity is exhausted](2026-11-28-gameserver-load-shedding.md) added room and member caps plus a `busy func() bool` seam on `Rooms`, but left every game to write its own overrun-ratio window, mailbox-backlog trigger, readiness hysteresis and handshake refusal (#1696). Without one shared busy rule in `pkg/online/gameserver`, rooms, `/readyz`, `/metrics`, the `rooms` admin command and `netplay.Auth` handshakes could disagree on whether a host is overloaded or flap rapidly at a threshold boundary.

## Decision

`Runner` tracks each match's recent tick durations and overrun flags in a bounded per-match circular buffer (`sampleRing`, capped at 16,384 samples per match) keyed by monotonic match IDs (with an active `*Match` lookup map cleared immediately on stop so stopped matches can be garbage-collected right away) under its own leaf mutex `loadMu`. `Runner.Load()` prunes samples older than `LoadPolicy.Window` (default `10s`), deletes stopped matches once their samples expire, merges samples sharing a match `Name` so Prometheus series stay unique, computes nearest-rank `P50`/`P99` and `OverrunRatio` per match and overall outside `loadMu`, reads each active match's `Match.MailboxBacklog()`, and updates a hysteresis-filtered `Busy` flag (`Runner.Busy()`).

### Busy rule and hysteresis

- **Mailbox backlog**: `Match.MailboxWarning` defaults to `3/4` of `Match.Mailbox` capacity (`768` for `1024`; negative disables). `MailboxBacklog()` latches true at `>= warn` and clears at `<= warn/2` or on `stopMailbox()`. Any active match in backlog warning trips `Busy = true` immediately.
- **Overrun ratio**: Once the runner has been active for at least `LoadPolicy.Window` (avoiding single-tick startup spikes), `Overruns / Ticks > LoadPolicy.OverrunRatio` (default `0.05`; negative disables overrun triggers) trips `Busy = true`.
- **Recovery hysteresis**: While `Busy` is true, it clears only when every match mailbox warning is false, `OverrunRatio <= ClearRatio` (default `OverrunRatio / 2`), and that healthy state holds continuously for `LoadPolicy.Cooldown` (default `Window / 2`; negative disables time cooldown).

### Readiness, admission, handshakes and observability

- **Rooms**: `Capacity` gains additive `OverrunRatio` and `Window` fields, and `Rooms.SetLoad(c, load)` wires `Runner.Load` onto the existing lock-free `SetCapacity` seam without changing `SetCapacity`'s signature. Resuming members continue to pass `Join`.
- **Readiness**: `NewHealthWith(ready, metrics, WithLoadReadiness(runner.Load, hold))` (and `WithBusyReadiness` / `Health.SetBusyReadiness`) ANDs `!busy` into `/readyz` while keeping `/healthz` at `200`. Once busy reports true, `/readyz` flips to `503` immediately and stays `503` until busy stays false continuously for `hold` (`DefaultReadyHold`, `5s` when zero; any busy blip resets the hold timer). `busy()` runs outside `Health.mu` to prevent lock-order cycles. `WithLoadReadiness` also registers `LoadCollector(runner.Load)` on `/metrics`.
- **Handshakes**: `RefuseWhenBusy`, `RefuseHelloWhenBusy` and `RefuseIdentifyWhenBusy` wrap `netplay.Auth.Verify`, `VerifyHello` and `Identify` and return `&netplay.RejectError{Code: netplay.RejectServerFull, Reason: "busy"}` before running `next`. Because `netplay` transports check `sessionTable.resume` before `sessionTable.verify`, dropped peers still resume within their grace period while the host sheds new connections.
- **Operator visibility**: `AdminCommands.Load` appends the runner's load summary and per-match tick/mailbox stats to the `rooms` command, and `LoadCollector` exports `nsgo_server_load_*` and per-match `nsgo_server_match_*` gauges in Prometheus text exposition format.

## Alternatives considered

- **Change `Rooms.SetCapacity` and `NewHealth` signatures directly**: rejected because `tools/apidiffcheck` flags parameter type or variadic additions as incompatible changes; additive `Rooms.SetLoad`, `NewHealthWith` and `Health.SetBusyReadiness` keep all existing callers compiling cleanly.
- **Add a dedicated `RejectBusy` wire code to `netplay`**: rejected because it requires a wire schema bump across Go and TypeScript codecs, while `netplay.RejectServerFull` with `Reason: "busy"` already conveys structured server-capacity refusal on handshake v2.
- **Trigger `Busy` on any single match's overrun ratio or on the very first slow tick at startup**: rejected because one transient GC pause at startup or one outlier room on a large host should not immediately mark the whole host not-ready; requiring the initial `Window` warm-up and aggregate overrun ratio prevents hair-trigger shedding while keeping per-match ratios visible in `Load.Matches`.
- **Use a fixed-time bucket histogram instead of a sample ring**: rejected because exact nearest-rank `P50`/`P99` over arbitrary `Window` sizes is cheap on `Load()` (outside the hot tick path) while the circular buffer keeps per-tick recording O(1) and allocation-free in steady state.

## Consequences

- Benefits: Rooms, `/readyz`, `/metrics`, `rooms` admin output, and WebSocket/UDP/WebTransport handshakes act on one consistent load signal with double protection against flapping (`Runner` ratio + cooldown hysteresis, plus `Health` hold hysteresis), while in-progress matches and grace-period resumes are undisturbed.
- Costs: `Runner` retains up to 16,384 `tickSample` entries (~40 bytes each, ~24 KB at 60 Hz over 10s) per active match until samples expire; `Runner.Load()` sorts the active window's durations on each call. Callers that want `/readyz` to stay strictly in sync with `Runner.Load().Busy` without an extra `Health` hold pass a negative `hold` to `WithLoadReadiness`.

## Verification

- `pkg/online/gameserver/load_test.go` uses `testing/synctest` and a manual fake clock to verify startup warm-up, slow `Update` flipping `Busy` after `Window`, ratio and cooldown hysteresis on recovery, per-match `P50`/`P99` sorting, `Match.MailboxWarning` and half-threshold backlog hysteresis, `Rooms.SetLoad` refusal vs resume, `Health` `/readyz` hysteresis and `LoadCollector` strict Prometheus exposition, `RefuseWhenBusy`/`RefuseHelloWhenBusy`/`RefuseIdentifyWhenBusy`, `AdminCommands.Load`, and concurrent `-race` safety.
- `pkg/online/gameserver/load_native_test.go` verifies real WebSocket and UDP servers with `RefuseWhenBusy` refuse new handshakes with `RejectServerFull` (`"busy"`) while allowing dropped clients to reconnect and resume.
