# Agent Note: gamedebug gameplay debugger, visual log, and JSON Lines format

Status: implemented

## Problem

Debug shapes from `pkg/tooling/gamedebug` are drawn for the current frame only, so when an AI or combat decision needs investigating several seconds later, nothing of what the systems logged along the way is left. Games also needed a way to inspect per-system state for the picked entity inside the in-game overlay (including on touch devices without an `F3` key) and scrub recorded per-step visual logs in the scene editor beside rolling replays. Issue #1732 specifies the gameplay debugger, built-in categories, visual log, JSON Lines file format, release stripping, editor Visual Log panel, and MCP query/scrub tools.

## Decision

1. **Gameplay debugger and built-in categories (`pkg/tooling/gamedebug`, `pkg/tooling/gamedebug/categories`)**:
   - `Category` keeps its existing `Name() string` and `Snapshot(entity string) []Field` interface so existing callers remain source-compatible; systems that also draw world-space debug overlays optionally implement `CategoryDrawer` (`Draw(entity string, d *core.Drawing)`).
   - `Overlay` holds registered categories (`Options.Categories`, `RegisterCategory`, `UnregisterCategory`), tracks the picked entity (`Options.PickedEntity`, `SetPickedEntity`), renders category fields and recent `VLog` entries in `Overlay.View`, draws `CategoryDrawer` overlays via `DrawCategories`, and recognizes a clean three-finger tap (<= 24 pt movement, <= 500 ms duration) via `HandleTouch` and `WrapView` in addition to `ToggleKey`.
   - Built-in category adapters (`Ability`, `Stats`, `Perception`, `Perception3D`, `NavAgent`, `NavAgent3D`) live in a separate subpackage `pkg/tooling/gamedebug/categories` so `pkg/tooling/gamedebug` never forces `pkg/ability`, `pkg/stats`, or navigation packages into games that do not import them (such as `examples/caverun`).

2. **Bounded visual log (`VLog`) and JSON Lines format**:
   - `VLog` stores `VLogEntry` (messages from `Log`/`Logf` and `Category` snapshots from `Snapshot`) and `VLogShape` (from `Shape`, `ShapeWith`, and typed helpers `Line`, `Arrow`, `Circle`, `Box`, `Path`, `Text`) in separate fixed-capacity rings (`DefaultVLogCapacity` = 4096 when `NewVLog` gets <= 0), overwriting the oldest record when full without copying the rest.
   - Queries (`Entries`, `FilterEntries`, `Shapes`, `Entities`, `Categories`, `StepRange`) return deterministic slices; empty string filters match any and `to == 0` means no upper bound.
   - `ShapeOverlay.DrawVLogShapes` and `Overlay.DrawVLog` render recorded shapes into a `*core.Drawing`.

3. **Release build stripping (`-tags release`)**:
   - `vlog_release.go`, `gameplay_release.go`, `release.go`, and `categories/categories_release.go` compile under `//go:build release` and replace `VLog`, gameplay debugger categories, three-finger tap detection, and shape drawing with zero-cost no-ops. `Snapshot` and category adapters do not call callbacks, `ReadVLog`/`LoadJSONL` return an explicit error, and `TestReleaseBuildLinksNoOverlayCode` asserts via `go tool nm` that release binaries link none of the VLog or gameplay debugger implementation symbols.

4. **Editor Visual Log panel, rolling replay companion file, and MCP tools (`pkg/editor`, `pkg/editor/editormcp`)**:
   - `Editor.PlayVLog()` attaches a bounded `*gamedebug.VLog` to Play mode; `SavePlayRollingReplay` writes a companion `<scene>-<frame>.vlog.jsonl` (`ReplayVLogPath`) atomically beside `<scene>-<frame>.replay.yaml` whenever the log is non-empty, leaving `.replay.yaml` strictly version-2 compliant.
   - `PanelVisualLog` (`VisualLogPanelView`, `CmdVisualLog`) docks at the bottom with Spec palette tokens only, full EN/ZH catalogs, entity search, entity list, category and level filters, and an interactive step timeline scrubber. Scrubbing sets `Editor.VisualLogStep()` and `drawVisualLogOverlay2D` redraws matching recorded shapes over the paused viewport.
   - `pkg/mcp` exposes `game_vlog_read` for live games; `pkg/editor/editormcp` exposes `visual_log_query` (optional project-relative `.jsonl` load + entity/search/category/level/step-range filtering) and `visual_log_scrub` (scrubs panel and redraws shapes with optional viewport PNG).

## File format

`WriteJSONL` writes deterministic JSON Lines: a header `{"format":"gamedebug.vlog","version":1}` (`VLogFormat`, `VLogVersion`), then every entry and then every shape in recorded order, each line tagged `"type": "entry"` or `"type": "shape"` with lowercase keys. `VLogShape` supports optional `omitempty` fields `category`, `radius`, `text`, and `color` so minimal shapes keep identical wire bytes while typed shapes round-trip losslessly. `ReadVLog` (and `VLog.LoadJSONL`) must refuse a missing or unknown header, an unknown record type or level, and unknown fields (`DisallowUnknownFields`). The entry is `tooling/gamedebug#vlog` on the File Formats page, checked by `TestFormatsPage`.

## Alternatives considered

- **Adding `Draw(entity string, d *core.Drawing)` directly to `gamedebug.Category`**: would unify snapshot and drawing on one interface, but breaks existing `Category` implementers and fails `apidiffcheck`. Keeping `Category` unchanged and adding optional `CategoryDrawer` preserves full backwards compatibility.
- **Importing `pkg/ability`, `pkg/stats`, and `pkg/pathfind` directly from `pkg/tooling/gamedebug`**: simpler import path for callers, but pulls ability and stats into every game that imports `gamedebug` (including `examples/caverun` and web startup budgets). Placing built-in categories in `pkg/tooling/gamedebug/categories` keeps `gamedebug` lightweight and cycle-free.
- **Embedding visual log records inside `.replay.yaml`**: would keep replay and logs in one file, but `pkg/replay` version 2 strictly refuses unknown fields and binary-free streaming JSON Lines is far easier to grep and append. Writing a companion `.vlog.jsonl` beside `.replay.yaml` keeps both formats strictly schema-valid.
- **Unbounded in-memory log or binary capture**: unbounded memory grows indefinitely on mobile, and binary captures cannot be diffed or inspected as text; bounded rings + plain-text JSON Lines satisfy both constraints.

## Consequences

- **Benefits**: games can inspect picked entities across built-in and custom systems on desktop and touch devices, record per-step messages and shapes, export `.vlog.jsonl` automatically alongside rolling replays, scrub shapes over the paused editor viewport, and query/scrub via MCP — with zero runtime or binary-size cost under `-tags release`.
- **Costs**: callers that want built-in system categories import `pkg/tooling/gamedebug/categories` in addition to `pkg/tooling/gamedebug`. Entries and shapes remain serialized in two sequential runs (entries then shapes) so readers merging a unified timeline sort or index by `step`.
