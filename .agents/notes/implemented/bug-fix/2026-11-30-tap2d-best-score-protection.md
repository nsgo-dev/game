# Agent Note: Tap2D protects unreadable best scores

Status: implemented

## Problem

Tap2D loaded zero whenever its best-score slot could not be read. The first tap scored a point and wrote it over the existing slot, even when the store refused a newer version or the player still had unrecoverable damaged copies.

## Decision

The [Tap2D template](../architecture/2026-11-29-tap2d-template-1529.md) keeps the original score slot untouched for the session after an unsuccessful load. `ErrNotFound` starts an ordinary saveable run. The pinned store tries a backup when a compatible primary is damaged. `LoadChecked` treats a negative score as damaged so the store can try the same backup path for an invalid value.

English and Chinese notice tables keep the [technical save diagnostic](../feature/2026-11-29-save-diagnostics-1570.md) in copyable details with the slot, game version and build. Retry writes the latest in-memory best score and a typed quota error explains when to free space. Keyboard activation of the notice buttons clears the pending tap action so Enter and Space can act on the focused button without scoring.

## Alternatives considered

- Replace unreadable data on the first new score. This keeps saving available, but can overwrite progress that a compatible build or a backup restore could still recover.
- Block play on a failed load. That draws attention to the problem, but the game can still run and track session scores while keeping the original slot intact.

## Consequences

Players can continue a run and see the current session's best while the old slot stays protected. Write retries persist the latest score. Successful recovery from a usable backup resumes ordinary saving, since the template's current pin returns success without identifying the recovered copy. Generated-project tests cover the read guard, original primary and backup bytes, negative scores with a usable backup, quota and retry, and keyboard input on notice controls.
