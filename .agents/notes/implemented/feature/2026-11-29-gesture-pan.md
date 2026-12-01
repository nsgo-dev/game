# Agent Note: Two-finger gesture pan and touch claiming

Status: implemented

## Problem

Games could detect pinch scale but had to reimplement touch tracking to move a camera with two fingers, could not zoom around the fingers' midpoint, and could not use gestures beside on-screen buttons: a touch on a bound touch region or a `TouchControls` stick also raised taps and swipes.

## Decision

`GestureRecognizer.Pan` reports how far the two fingers' midpoint moved between the previous `Update` and the latest one, adding up every `TouchMove` in between, and is valid when exactly two fingers are down at that `Update`. Resting fingers give a valid zero delta, and a finger touching down or lifting restarts the accumulation, since movement before it belongs to a different pair. The zero value remains safe and single-touch gestures report no pan.

`PinchCenter` returns the midpoint of the two fingers after `MapPoint`, and `PinchStepScale` the spacing ratio since the previous `Update` (1 when it did not change), beside the existing total `PinchScale`. `GesturePan` is raised on each `Update` in which the midpoint moved, carrying the movement in `GestureEvent.Delta` and the midpoint in `GestureEvent.Position`; a resting step reports a valid zero `Pan` and no `GesturePan`.

Touch claiming is by where a touch begins: a touch that starts inside a region bound to the recognizer's `Actions`, or inside a `TouchControls` control bound to it, is recorded as ignored by ID and stays out of gestures until it lifts. The recognizer asks `Actions`, which checks its live `TouchRegion` bindings after its own `MapPoint` and the placed frames of every bound `TouchControls`; `GestureRecognizer.Ignore` lets a game claim touches for on-screen controls outside those. A touch that starts elsewhere remains a gesture even if it crosses a region later, because claiming only at touch-down is what keeps the rule order-independent and lets one finger on a button coexist with a gesture on the playfield.

`tilemap.Camera.ApplyPinchPan` applies the per-step state in one call. It anchors the world point under the midpoint before `Update` to the midpoint after it, so a two-finger drag moves the world with the fingers and a pinch keeps its midpoint's point fixed; the shake offset is a drawing offset and is not folded into the anchor. The camera takes a small `TwoFingerGesture` interface (`Pan`, `PinchCenter`, `PinchStepScale`) rather than importing `pkg/input`, so `tilemap` stays a lower layer.

## Alternatives considered

Keeping the latest move's delta and clearing it on `Update`: simpler, but it still drops the moves before the last one when touch events arrive faster than steps. Exposing each touch's raw coordinates would force every caller to duplicate midpoint arithmetic and previous-frame tracking. Emitting only a pan gesture event would lose the continuous delta needed by cameras.

Having `Camera.ApplyPinchPan` remember the previous pinch scale and use `PinchScale` (total ratio): it would put hidden state in a value type that games copy (`Parallax`, per-frame camera literals), and the first call after a pinch start would need special cases. A per-step ratio on the recognizer keeps the helper stateless.

Claiming at touch-move time by whether the point currently lies in a region: a gesture could start on the playfield and still double-fire when it ended over a button. Claiming by start point makes each touch belong to exactly one owner for its whole life.

Requiring every game to wire `Ignore` with `TouchControls.ClaimsTouch`: correct but easy to forget, so `TouchControls.BindActions` registers the layer on `Actions` and a recognizer bound to the same `Actions` claims automatically.

## Consequences

Map, strategy and puzzle games can drive a `tilemap.Camera` with `PinchScale`, `PinchCenter`, `Pan` and `ApplyPinchPan` without tracking touch IDs, and can place buttons and sticks over the playfield without gestures firing beneath them. The claim rule is start-position only: a gesture that starts on the playfield and ends over a region still presses that region for the steps it is under it, which is how `TouchRegion` already reads touches.
