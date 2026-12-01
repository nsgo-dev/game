# Agent Note: Asynchronous saves and slot headers

Status: implemented

## Problem

Save slots needed metadata listing without decoding large game values and asynchronous persistence for autosaves without blocking the engine goroutine.

Sending a `StorageBackend` operation to a worker can access or mutate NSGo's reactive graph outside its owning goroutine. `Storage.SetItem` persists the value and then calls the graph's watchers in the same call. Its graph ownership check can panic after the write.

## Decision

Keep headers in the existing JSON envelope and expose `Headers`, `SaveAsync`, `LoadAsync`, and `Flush`. Values are marshaled on the caller's goroutine. File and custom worker backends process queued saves and loads in per-slot FIFO order.

`enqueueAsync` runs operations and completions on the caller's owning scope for `StorageBackend`, including wrappers exposing it through `Unwrap() Backend`. `LoadAsync` uses the same dispatch because loading can read graph signals and write a repaired primary from the backup.

## Alternatives considered

- A separate index file could drift from the atomically replaced save envelope.
- Unordered goroutines would let an older autosave overwrite a newer submission.
- `Scope.Post` could defer a storage operation to the owning graph, but the `core.Storage` handle has no public way to obtain that scope. Posting the work still performs it on the graph, and an on-scope `Flush` waiting for that post would block the operation from starting.

## Consequences

Existing envelopes remain readable, and callers can list headers before loading data. File completions run on the worker, and callers use `Flush` before suspension or shutdown. Scope-backed completions run before their operation returns, so those calls can still block the graph on persistence or decoding. Moving that persistence off the graph needs an NSGo storage operation that handles host I/O separately and delivers reactive notifications on the owning graph.

## Verification

The save package tests cover ordered same-slot saves, worker load completion and flush waiting. `TestStorageAsyncRunsOnOwningScope` uses real NSGo storage and updates a scope signal from completions on both direct and wrapped storage backends. `BenchmarkSave5MB` and `BenchmarkSaveAsync5MBEngineGoroutine` compare synchronous persistence with the caller-side marshal and enqueue cost of asynchronous persistence using a 5 MiB payload; the asynchronous benchmark stops timing before `Flush` so worker I/O is not counted as engine-goroutine work.
