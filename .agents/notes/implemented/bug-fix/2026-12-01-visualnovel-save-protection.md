# Agent Note: VisualNovel save slot protection

Status: implemented

## Problem

VisualNovel asked before overwriting a used slot, but the confirmed write did not check whether the current build could read the existing payload. Newer or unreadable slots could therefore be replaced.

## Decision

VisualNovel preflights each slot with `LoadChecked` before saving. Missing and readable slots remain writable. Errors block that slot for the session and show a localized notice. Failed loads also block the slot so a story-mismatched save is not later replaced without explanation.

## Alternatives considered

- Checking only the overwrite confirmation would preserve the existing menu flow, but confirmation says nothing about payload compatibility and would still erase newer saves.
- Blocking every slot after one error would protect data but prevent independent slots from being used. The guard is tracked per slot.

## Consequences

Unreadable and newer saves remain available to a compatible build. A successful write clears the slot's temporary block. The test drives a newer-version slot through the normal save path and verifies both the localized notice and preserved payload.

