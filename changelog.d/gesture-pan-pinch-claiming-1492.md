### Added

- `game/input`: `GestureRecognizer` reports the two-finger pinch center and the per-step pinch scale, raises a `GesturePan` gesture while two fingers move, and ignores touches that start on a bound `TouchRegion` or a `TouchControls` control so a gesture and an on-screen action never fire for the same touch (#1492).
- `game/tilemap`: `Camera.ApplyPinchPan` applies a `GestureRecognizer`'s two-finger pan and pinch while keeping the world point under the fingers' midpoint fixed (#1492).
