# Agent Note: Restore nested cutscene poses when seeking outside control clips

Status: implemented

## Problem

A parent timeline's control clip owns a nested `TimelinePlayer`, but `seekNestedCutscenes` only stopped the child when a seek moved outside the clip. Seeking backwards before the clip therefore left the child pose applied to the shared scene. Seeking after the clip also left whichever in-window pose had been evaluated most recently, so direct scrubbing and fixed-step playback could disagree.

## Decision

`seekNestedCutscenes` restores the nested player with `Reset` when the parent timestamp is before its control clip. When the timestamp is at or beyond the clip end, it seeks the child to the clip's final local timestamp, clamped to the child length, then stops child music and playback state. In-window seeks continue to evaluate the child at the parent-relative timestamp. This keeps nested actor, animation, activation and IK poses deterministic across backward and forward scrubs while preserving the child's own nested tracks.

## Alternatives considered

- Only clear the shared scene object snapshots in the parent. Rejected because nested players can own actor, animation, activation, IK and further nested state that requires the child's complete reset semantics.
- Stop the child without evaluating its final timestamp after the clip. Rejected because a seek after the clip must match playback that stepped through the clip and reached its final pose.

## Consequences

Seeking before a nested control clip now restores the child baseline, and seeking after it shows the same final pose as stepped playback. Reset may notify the nested target's reset hooks while restoring its snapshots. The regression test covers before, inside and after seeks for a nested actor track, while the shared path applies to every nested track kind.
