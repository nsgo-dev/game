# Agent Note: Avoid cross-goroutine scope disposal reads in movie recording

Status: implemented

## Problem

Movie frame writers and completion callbacks run on worker goroutines while the owning NSGo scope can be disposed by the test or host goroutine. Reading `Scope.Disposed()` from those workers raced the scope's unsynchronized disposal flag and intermittently failed the race detector when a live movie stopped during cleanup.

## Decision

Worker paths use `Scope.Post` directly instead of checking `Scope.Disposed()` first. `Scope.Post` provides the cross-goroutine boundary and skips callbacks after disposal on the graph goroutine. Frame completion, pause restoration and `OnDone` callbacks all follow this rule.

## Alternatives considered

- Keep checking `Disposed` before posting: rejected because the read itself races disposal.
- Add a lock around the external scope: rejected because the scope owns its graph state and does not expose a lock that callers may safely hold.
- Wait for every worker before disposing the scope in each test: rejected because production hosts can dispose scopes independently and the runtime boundary must remain safe.

## Consequences

Movie workers no longer race scope disposal, and callbacks naturally become no-ops when the scope is gone. The implementation may enqueue a post just before disposal, but NSGo drops it under the scope's graph lock. Tests cover live-scope stop and manifest validation together under the race detector.

## Verification

`go tool nsgo test ./pkg/tooling/gamedebug -run 'TestRecordMovieOnLiveScopeStopFromEngineGoroutine|TestMovieManifestRoundTripAndValidation' -count=3` passes.
