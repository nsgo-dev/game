# Agent Note: Roguelike2D protects unreadable startup saves

Status: implemented

## Problem

The [original template](../feature/2026-11-25-template-roguelike2d.md) started a fresh run on any read or resume failure. Entering the first floor immediately overwrote an unreadable run. A run ending also overwrote unreadable records. Newer saves were already protected individually, but players received no explanation. A structurally valid primary could fail the game-specific resume checks and hide a usable backup.

## Decision

The game runs `resumeRun` within `Store.LoadInfo` so the backup gets the same dungeon, actor and position checks as the primary. It sets the startup outcome for each slot before starting a new run. Missing slots start normally. An unrecoverable run or records slot stays read-only for the session, including deletion on permadeath for the former. The other slot continues using its own startup outcome. New progress remains available in memory.

The template pins `v0.3.1-0.20261130080329-a18e5c28b83e`, the first main commit with both [backup reporting](../feature/2026-11-30-save-recovery-quarantine.md) and [payload validation before backup rotation](../feature/2026-11-30-save-payload-validation.md). `LoadInfo` explains a recovered copy. Before the first successful replacement write, a store validates the candidate and existing copies for that slot, keeping a structurally valid but rejected primary from overwriting the readable backup. Ordinary per-turn saves use the normal store after that write succeeds.

The localized notice describes the outcome and affected slot beside the HUD. Keeping it separate from the dungeon layout preserves the pixel-perfect viewport scale in landscape. **Save details** shares [diagnostics](../feature/2026-11-29-save-diagnostics-1570.md) and the version and build. Keyboard activation clears the pending wait or restart input.

## Alternatives considered

- Keep the old pin and use `LoadChecked` at startup. That tries a readable backup, but the old writer only checks envelope structure. A semantically rejected primary could replace that usable backup, even if the replacement write fails.
- Validate every turn's save by rebuilding the run. That would also catch malformed writes produced after startup. The game already creates valid run snapshots, so the extra floor generation and actor checks are needed only until the first successful replacement after recovery.

## Consequences

Only the affected slot becomes read-only or uses validated recovery writes. Protecting an original unreadable slot means a fresh run in that session can still be lost on exit. A readable backup resumes the game and preserves ordinary saving and permadeath. A failed first write may repeat validation next turn while preserving the readable backup.

## Verification

Generated-project tests exercise startup overwrite protection, independent slot writes and deletion, game-specific backup recovery, a full-storage replacement attempt, and a successful retry. Native macOS tests exercise details and capture the startup notice. The pin resolves to main through `go list -m` and the rendered project's `go mod tidy`.
