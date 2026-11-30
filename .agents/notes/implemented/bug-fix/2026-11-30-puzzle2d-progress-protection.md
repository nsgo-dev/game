# Agent Note: Spark Slide protects unreadable progress

Status: implemented

## Problem

Spark Slide starts with an empty star map when it cannot read progress. The next level win used to write that map to the same slot, replacing a newer save or the remaining unreadable copies. The level-select warning described a write failure even when startup could not load the slot.

## Decision

The [Spark Slide template](../feature/2026-11-25-template-puzzle2d.md) keeps the slot read-only for the session after an unsuccessful startup load. `ErrNotFound` still starts a saveable first session. A successful load from a backup still allows ordinary play and writes. Every win continues to update stars and unlock levels in memory.

The root shows the notice on both screens. The template reads [save diagnostics](../feature/2026-11-29-save-diagnostics-1570.md) from its pinned game module and checks NSGo's typed quota error, which that pin leaves wrapped. The player guidance uses the embedded English and Chinese catalogs. Details expose the raw diagnostic, slot, game version and build for support. Keyboard activation of a notice button clears the pending game action so a focused button can open or copy details without starting a level. For write failures, retry sends the current star map through the same path as autosaving.

## Alternatives considered

- Block writes only for newer saves. That would keep saving available after an unreadable slot, but a later win would replace a damaged copy that the player might still recover.
- Stop at a startup error screen. That makes the issue immediately visible and avoids writes, but the puzzle can run with an empty star map. A persistent notice lets the player continue while explaining that current stars are temporary.

## Consequences

An unreadable save remains available for recovery without blocking play. New stars from that session are temporary. A write failure keeps stars in memory until a successful write or until the app closes. The pinned `Load` API returns success for a usable backup without reporting the source copy, so successful recovery does not display a notice.

Generated projects test the newer and damaged slots through a win, confirm that backup recovery can still save, and fill NSGo storage to verify that a later retry writes all wins from the session.
