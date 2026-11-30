# Agent Note: Racing3D preserves unreadable ghosts

Status: implemented

## Problem

Racing3D ignored a malformed or mismatched best-lap ghost at startup. A later best lap replaced the raw slot, removing bytes that could help recover the player's record.

## Decision

The template marks a rejected ghost slot read-only for the session and shows the existing error text. A newly recorded best still races in memory, but the old storage bytes remain untouched. A GPU-independent parser seam validates malformed, mismatched-track and mismatched-rate ghosts, and the save policy test verifies rejected slots cannot write.

## Alternatives considered

- Delete the rejected ghost on startup. That makes the next save simple, but loses the only support artifact and silently discards a player's record.
- Keep parsing failures silent. That preserves bytes but gives no indication why the next best lap does not persist.

## Consequences

Players can continue racing and see a fresh best in the current session. The old ghost survives until a later explicit recovery policy replaces it. The existing error text carries the guidance without adding a new localized catalog to the 3D template.

## Verification

The generated template runs the parser and read-only policy tests without GPU startup. Existing GPU playthroughs remain unchanged.
