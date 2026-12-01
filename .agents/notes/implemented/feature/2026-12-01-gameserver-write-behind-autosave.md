# Agent Note: Write-behind autosave for persistent server worlds

Status: implemented

## Problem

A dedicated server hosting a persistent world must checkpoint state periodically and on shutdown without stalling `Match.Update` on disk or database latency, and without racing tick mutations during serialization. `pkg/online/gameserver` had no write-behind persistence hook beyond `Match.OnStop`, and `pkg/save`'s atomic file-write and `.bak` rotation logic lived inside a package that imports NSGo `core`, making it unusable from core-free dedicated server binaries.

## Decision

Add `gameserver.Autosave`, `gameserver.Store`, and `gameserver.FileStore` in `pkg/online/gameserver`, and extract `pkg/save`'s core-free file staging, `.bak` rotation, directory syncing, stale `.save-*.tmp` cleanup, and portable filename validation into `internal/savefile` so both `pkg/save` and `pkg/online/gameserver` share identical durability mechanics without importing NSGo.

### Write-behind contract

- `MarkDirty(key)` records dirty state under a mutex in O(1) and coalesces repeated marks for the same key. The key's first dirty mark starts its `Every` timer (`DefaultAutosaveInterval`, 30 seconds when zero or negative); subsequent marks before snapshotting do not push that deadline forward.
- `Attach(m)` registers `Autosave` on `Match` through an unexported hook separate from `Match.Mailbox`, so autosave snapshots never compete with mailbox capacity. `Runner.runMatch` steps attached autosaves on the match goroutine right after `Update` finishes, and wakes between ticks on a dedicated channel when an external `Flush(ctx)` arrives, so `Snapshot(key)` always observes consistent between-tick state. Panics in `Snapshot` go through `Runner.OnPanic` like `Update`.
- Snapshotted bytes are cloned and handed to an on-demand background writer goroutine that exits when its queue drains (no permanent goroutine leak). Pending writes coalesce by key in the queue so a newer snapshot supersedes an unwritten older one.
- A failed snapshot or `Store.Write` reports through `OnError`, leaves the key dirty (unless a newer snapshot is already queued), and schedules retry with exponential backoff (`min(Every, 1s)` doubling up to `max(16*Every, 5m)` when `Every >= 1s`, or `16*Every` for sub-second test intervals). Retries take a fresh snapshot on the match goroutine so the latest world state wins.
- `Flush(ctx)` ignores `Every` and backoff, snapshots all dirty keys (on the match goroutine if the match is ticking, or directly once the tick loop has exited such as inside `Match.OnStop` or when unattached), and waits until those snapshots plus any already-queued or in-flight writes finish or `ctx` expires. Write outcomes are tracked while any `Flush` is between snapshotting and waiter registration so fast failures cannot be missed.

### Shared core-free file store (`internal/savefile` and `gameserver.FileStore`)

- `internal/savefile` holds only standard-library code (`WriteTemp`, `WriteAtomic`, `WriteStaged`, `WriteWithBackup`, `SweepStaleTemps`, `SyncDir`, `DirSyncUnsupported`, `ValidateName`) and is listed in `internal/repocheck/headless_deps_test.go` alongside `./pkg/online/gameserver/...` so neither can ever depend on NSGo.
- `pkg/save`'s `FileBackend` delegates staging, atomic backup/damaged writes, directory sync, stale temp cleanup, and slot-name validation to `internal/savefile`, keeping all `pkg/save` behavior and tests unchanged.
- `gameserver.FileStore(dir)` writes each key as plain-text YAML or JSON via `savefile.WriteWithBackup`, keeping the previous valid copy as `<key>.bak`. `Write` refuses empty, binary (such as `encoding/gob`), or syntactically invalid YAML/JSON payloads before touching disk, and refuses invalid names, `.bak`/`.tmp` suffixes, and case-insensitive collisions. `Read` falls back to `<key>.bak` when the primary copy is missing, unreadable, or corrupt.

Related: [Match async jobs return on the tick](2026-11-29-gameserver-async-jobs.md) provides general one-shot background jobs (`gameserver.Go` / `Match.Serial`) without dirty coalescing, backoff, or periodic snapshots; `Autosave` complements it for persistent world state and exposes `Flush(ctx)` for `OnStop` and [ordered server drain](2026-12-01-server-ordered-drain-1327.md).

## Alternatives considered

- **Wrap `Match.Update` inside `Attach(m)`**: simpler than adding a hook on `Match`, but mutating `m.Update` races if `Attach` is called after start, breaks if the caller assigns `m.Update` later, and cannot wake a slow-ticking match between ticks for an external `Flush(ctx)`.
- **Build `Autosave` on top of `Match.Serial` and `Match.Call`**: reuses existing async primitives, but `Match.Call` shares `Match.Mailbox` capacity (risking `ErrMailboxFull` during shutdown flushes), and `Match.Serial` executes every queued write in FIFO order instead of coalescing stale snapshots in flight.
- **Import `pkg/save` directly from `pkg/online/gameserver`**: avoids a new internal package, but `pkg/save` imports `github.com/nsgo-dev/nsgo/core` for `StorageBackend` and `core.StorageFullError`, which violates the headless dedicated-server dependency boundary enforced by `TestHeadlessPackagesDoNotDependOnNSGo`.
- **Keep a permanent background writer goroutine per `Autosave`**: slightly simpler queueing, but requires an explicit `Close()` method in the API or leaks a goroutine per match. Spawning the writer on demand and exiting when the queue empties needs no `Close()` while staying leak-free.

## Consequences

- **Benefits**: persistent worlds save periodically and on shutdown without stalling `Update` or racing tick mutations; dirty bursts coalesce in both dirty tracking and the writer queue; transient store failures back off and persist the latest state on recovery; `FileStore` and `pkg/save.FileBackend` share one tested atomic-write and `.bak` implementation with zero NSGo dependency in headless builds.
- **Costs**: `Snapshot` runs on the match goroutine between ticks, so very large worlds must partition state into smaller dirty keys (such as chunks) rather than serializing the entire world in one key; callers must not invoke `Flush` from inside `Match.Update`; `FileStore` validates YAML/JSON syntax on every write and read, adding minor CPU work on the writer goroutine in exchange for rejecting binary/corrupt payloads before they replace a valid `.bak`.
