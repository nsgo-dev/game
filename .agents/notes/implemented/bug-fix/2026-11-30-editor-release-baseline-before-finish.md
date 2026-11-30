# Agent Note: Write the release baseline before the build stops reporting as running

Status: implemented

## Problem

`Editor.WaitReleaseBuild` reads `e.buildRelease.run` and waits on `run.done` only when it finds a run. The release worker cleared `e.buildRelease.run` under the lock at the end of its loop, unlocked, and only then wrote `build/last-release.yaml`. A caller that read the pointer after it was cleared but before the write returned from a "finished" build whose baseline was not on disk yet; `TestBuildReleaseMeasuresRealWasmAndAABFixturesAndBudgets` failed intermittently on CI this way, with a build fast enough that the worker often reached that window before the test asked.

## Decision

The worker collects the measured artifacts, releases the lock, writes the baseline, and only then clears `e.buildRelease.run` and finalizes preset and status state under a second lock. While the run pointer is set, `WaitReleaseBuild` waits for `run.done`, which is still closed after every side effect; once it is cleared, the baseline is already written. File I/O stays outside the build lock, and the rest of the final state update keeps its single critical section.

## Alternatives considered

- **Write the baseline inside the existing critical section**: removes the window with the smallest diff, but holds `buildRelease.mu` across path resolution and a file write, which stalls every snapshot and status read for the duration.
- **Have `WaitReleaseBuild` wait on a build-completion channel that outlives the run**: needs a second done-like field on the editor, cleared when a new run starts, and leaves two signals that must be kept in step; clearing the run after the write keeps one signal.

## Consequences

- `WaitReleaseBuild` returning, or `ReleaseBuildRunning` turning false, now means the baseline is already on disk; a slow filesystem delays the build's reported completion instead of racing it.
- The regression is only observable through a scheduling window, so the existing real-measurement test gains the guarantee rather than a new test being added.
