# Agent Note: Game-defined validation of saved payloads

Status: implemented

## Problem

A structurally valid save can hold game data that no longer loads. When the game recovers from a usable backup and later saves, rotating the failed primary into the backup would overwrite the only previously usable copy. If neither copy is usable, saving also loses the rejected primary unless the store can recognize it.

## Decision

`WithPayloadValidator` runs one pure, version-aware check on encoded game data and on supported copies during load. It sees the original stored JSON ahead of migration. The built-in backends use the same check for existing copies within their write lock. A rejected primary is kept out of the backup, and the normal [quarantine rule](2026-11-30-save-recovery-quarantine.md) preserves its bytes when there is no usable backup. A new `Store` configured with the same validator makes the same decision without loading the slot first.

The validator may run on a worker and receives only the input version and its data. It avoids using game state, a particular load destination, or side effects to decide whether a backup can be overwritten. The built-in version rejection precedes validation during load. Save headers still come from envelopes without interpreting their contents as game data.

## Alternatives considered

Keeping rejection state from a call to `LoadChecked` would reuse the game's existing check. That state depends on the chosen destination and check for that call, and a new store would lose it. A configured check applies consistently during replacement and across restarts.

Writing a persistent marker for every rejected load could preserve that judgment on the next write. That adds durable writes to otherwise read-only checks and creates a race between recording the rejected version and saving a new one. Checking the existing copies inside the backend lock also preserves atomic write behavior.

## Consequences

Games that need semantic validation provide a version-aware check and use it when they reopen the store. The extra reads already occur when the built-in backends rotate or quarantine prior copies. The callback adds JSON validation work when enabled. Custom backends retain their existing write semantics, and the store still checks new and loaded data.

## Verification

`TestPayloadValidatorPreservesDamagedProgress` exercises both backends, including a fresh store, a rejected new write, preservation of a valid backup after recovery, and exact quarantine bytes when both copies fail validation. It also verifies the file backend's asynchronous write path.
