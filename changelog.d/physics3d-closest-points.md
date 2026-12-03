### Added

- `pkg/physics3d`: `ClosestPoints(a, b)` returns the nearest points of two shapes and the distance between them, measured with GJK for every convex shape pair and child by child for compounds; overlapping pairs report `overlap` true in agreement with `TestShapes` (#3094).
