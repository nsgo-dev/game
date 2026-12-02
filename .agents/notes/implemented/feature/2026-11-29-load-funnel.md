# Agent Note: Web load funnel schema and consent boundary

Status: implemented

## Problem

For web games the largest player drop-off happens before Go runs (page open, `.wasm` download, and WebAssembly compilation), followed by Go initialization, first frame, first asset group load, and first playable. Development startup timings ([startup timings in development builds](2026-11-30-game-startup-timing.md)) measure local builds and CI budgets, but real players need one field-collected `load` funnel event per session that combines loader milestones with Go milestones, records bytes downloaded, GPU backend, and background-tab throttling (`page_hidden`), and strictly respects analytics consent.

## Decision

`liveops.LoadFunnel` (`pkg/online/liveops/loadfunnel.go`) collects loader and Go startup milestones into **at most one** consent-gated `load` event per session delivered through `liveops.Analytics` (and compatible with `BatchProvider`'s flat-scalar validation in [durable analytics batches](../architecture/2026-11-28-analytics-batch-1646.md)).

### Canonical stages and timing contract

Stages follow one fixed canonical order:

1. `page_open`
2. `download_start`
3. `download_end`
4. `compile_end`
5. `go_start`
6. `first_update`
7. `first_frame`
8. `first_asset_group`
9. `playable`

- First valid mark wins for each stage; marks and metadata updates after `Finish` are ignored so retries and post-load events cannot mutate a session's load record.
- `MarkLoader(stage, elapsedMs)` ingests navigation-origin milliseconds (from `performance.now()`), rejecting non-finite (`NaN`/`Inf`) and overflowing values and clamping negative values to `0`.
- `RecordStartup(LoadStartup)` and `SyncStartup()` import `#1625` startup milestones. When `GoStart.Recorded` is true, timestamps share the browser navigation origin; otherwise Go-side marks (`Mark` and relative `RecordStartup` marks) anchor after the latest pre-Go loader stage (or `0` when no loader stages exist).
- `Finish` enforces monotonically non-decreasing timestamps along the canonical stage order so every derived duration (`download_ms`, `compile_ms`, `go_boot_ms`, `first_asset_group_load_ms`, `total_ms`) is non-negative even under clock skew or out-of-order callbacks.
- `SetPageHidden(true)` latches `page_hidden: true` for the session once the tab or app is hidden at any point before `Finish`; returning visible later never clears it, and hiding after `Finish` never taints an already completed load.

### Event schema (`EventLoad = "load"`)

Every property is a flat finite JSON scalar passing `analytics.ValidateEvent`:

- `<stage>_ms` (`int64`): cumulative elapsed milliseconds from funnel origin for each recorded stage (canonical stages emitted first; optional custom stages sorted lexicographically and bounded by `analytics.DefaultMaxProperties`).
- `download_ms`, `compile_ms`, `go_boot_ms` (`int64`, omitted if either endpoint is missing): interval durations between adjacent canonical milestones.
- `first_asset_group_load_ms` (`int64`, optional): load duration of the first `assets.Group`.
- `total_ms` (`int64`): total elapsed milliseconds to `playable`.
- `bytes` (`int64`, omitted if `0`): largest observed downloaded byte count.
- `gpu_backend` (`string`, omitted if empty): active GPU backend name (for example `"webgpu"`, `"webgl2"`, `"metal"`).
- `page_hidden` (`bool`, always present): whether the page or app was hidden during loading.
- `stage_order` (`string`): comma-separated canonical list of reached stages, capped to `analytics.DefaultMaxPropertyStringLength`.

### Host bridge and pre-Go abandon counts

- Until NSGo exposes loader timings directly (`nsgo-dev/nsgo#2688`), `LoadFunnel.AttachHost(cx)` subscribes to `HostEventLoadStage` (`"loadStage"`) on the [web host bridge](2026-11-29-web-host-bridge.md) and watches `cx.Env().Lifecycle()` to latch `page_hidden` on `core.LifecycleBackground`.
- `docs/en/liveops.md` and `docs/zh/liveops.md` document an opt-in JavaScript host module snippet that forwards `onProgress` stages via `player.hostEvent("loadStage", ...)` and optionally sends a `pagehide` `navigator.sendBeacon` carrying only `{ stage, page_hidden }` with zero user, install, device, or session identifiers when the author's consent policy permits anonymous aggregate abandon counts.

### Consent boundary

- **Zero events are sent from Go before consent allows analytics.**
- When `Finish()` runs while consent is `ConsentUnknown`, `LoadFunnel` freezes the finalized payload in memory only, subscribes to `Analytics`'s internal consent-change hook, and sends nothing.
- On transition to allowed consent (`SetConsent(ConsentGranted)` or `Consent.GrantAll`), `LoadFunnel` automatically flushes the single `load` event once and unsubscribes. `Flush()` also handles external `core.Storage` consent updates.
- On refusal or revocation (`ConsentDenied`, `Consent.DenyAll`, `ApplyGPC`, or `AgeGate` child mode), `LoadFunnel` immediately drops the pending payload and unsubscribes; a refused load is never retroactively replayed even if consent is later granted in settings.

## Alternatives considered

- **Sending one event per stage**: inflates event volume, breaks session funnel queries when retries occur, and risks partial delivery across consent boundaries. One frozen `load` event per session keeps analytics compact and deterministic.
- **Emitting nested stage maps or arrays**: would violate `analytics.ValidateEvent`'s flat JSON-scalar rule enforced by `BatchProvider` and `cmd/analyticsd`.
- **Requiring callers to manually call `Finish()` a second time after consent**: easy to forget when consent is granted through `gameui.ConsentScreen` on a shared `Consent` manager; subscribing while pending and immediately unsubscribing on emit/drop guarantees both automatic flush and zero listener leaks.
- **Shipping a built-in pre-consent beacon in `nsgo.js` or Go**: pre-consent network requests violate strict opt-in privacy policies in several jurisdictions. Keeping Go strictly silent before consent and leaving the identifier-free `pagehide` beacon as an explicit opt-in snippet in the host module documentation lets authors align with their own legal policy.

## Consequences

- Games get one end-to-end, race-safe, validation-compliant `load` event from `page_open` to `playable` that plugs straight into `BatchProvider`, `Consent`, `AgeGate`, `hostbridge`, and `#1625` startup marks.
- `Analytics` maintains a small internal consent-change listener list (`onConsentChange`), notified outside `Analytics.mu` after any `ConsentRevoker.Purge()`, adding no public API surface.
- In `-tags release` builds where `internal/startuptime` is compiled to no-ops, `SyncStartup()` is a no-op and games record Go milestones through `Mark(...)` or `RecordStartup(...)`.
- Direct NSGo loader timing propagation (`nsgo-dev/nsgo#2688`) will feed the same `MarkLoader` / canonical stage contract without changing the `load` event schema.
