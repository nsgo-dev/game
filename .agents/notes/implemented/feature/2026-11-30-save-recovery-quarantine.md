# Agent Note: Save recovery metadata and quarantine

Status: implemented

## Problem

Games receive the same successful load result after reading the latest save or recovering older progress. When both copies have malformed envelopes, a subsequent save replaces the damaged primary and loses bytes that might help support recover progress.

## Decision

`Store.LoadInfo` reports the primary error after successful backup recovery and includes the modification time of the file it read. `Load` and `LoadChecked` use the same fallback and validation path. A JSON type mismatch matches `ErrCorrupt` and retains its original typed error and location.

The built-in backends keep one damaged primary per slot before replacing it when the backup is missing or malformed. Files use `<slot>.json.damaged` and storage uses `<prefix>.damaged.<escaped slot>`. The file suffix follows `.json` because an existing slot named `<slot>.damaged` owns `<slot>.damaged.json`. The storage key reuses the slot escaping used by the primary and backup keys.

The preservation write completes before the primary is replaced. The [storage exhaustion sentinel](../bug-fix/2026-11-29-save-storage-full.md) also applies to that write. Quarantined copies have their own listing and discard operations.

## Alternatives considered

- Rename a damaged primary into quarantine. A rename avoids copying bytes on disk, but a failed replacement would leave the original slot without its primary. A copy keeps the original available during a retry and works with key-value storage.
- Record a timestamp in the save envelope. That would make the original save time available everywhere, but adds a field older readers reject and changes deterministic output. The file backend can report its existing backup metadata.
- Classify damage during a game-specific load and remember which contents to quarantine. That could catch more kinds of damaged progress, but games may load with different checks, seal keys, and schema versions. Envelope parsing applies the same test when a save is written, including after a restart.

## Consequences

A fresh save may require enough space for the staged replacement and the preserved primary. `Damaged` can retain a copy after its playable slot has been deleted. Custom backends may implement the optional metadata and quarantine methods without changing the required `Backend` interface. A structurally valid envelope refused during payload decoding, migration, validation, or seal verification needs a separate preservation policy.

## Verification

`go tool nsgo test ./pkg/save` exercises backup recovery metadata, exact damaged bytes, a failed quarantine and retry, and the ordinary slot namespace on both built-in backends.
