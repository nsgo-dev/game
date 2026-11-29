# Agent Note: Two-finger gesture pan

Status: implemented

## Problem

Games could detect pinch scale but had to reimplement touch tracking to move a camera with two fingers.

## Decision

`GestureRecognizer.Pan` reports how far the two fingers' midpoint moved between the previous `Update` and the latest one, adding up every `TouchMove` in between, and is valid when exactly two fingers are down at that `Update`. Resting fingers give a valid zero delta, and a finger touching down or lifting restarts the accumulation, since movement before it belongs to a different pair. The zero value remains safe and single-touch gestures report no pan.

The first version kept the delta of the latest `TouchMove` and never cleared it, so a camera reading `Pan` once per fixed step kept moving while the fingers rested and lost every move but the last one between two steps. Promoting the delta on `Update`, as the pinch events are, makes it a per-step value like the rest of the recognizer.

## Alternatives considered

Keeping the latest move's delta and clearing it on `Update`: simpler, but it still drops the moves before the last one when touch events arrive faster than steps. Exposing each touch's raw coordinates would force every caller to duplicate midpoint arithmetic and previous-frame tracking. Emitting a pan gesture event would lose the continuous delta needed by cameras.

## Consequences

Map and camera games can apply two-finger movement directly. Touch claiming and camera helpers remain follow-up work.
