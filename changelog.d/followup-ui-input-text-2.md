### Fixed

- `game/input`: `GestureRecognizer.Pan` adds up every two-finger move between two `Update` calls instead of keeping only the last one, and returns a zero delta while the fingers rest instead of repeating the last movement on every step, which made a camera driven by it keep drifting (#1492).
