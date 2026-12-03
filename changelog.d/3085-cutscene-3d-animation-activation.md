### Fixed

- `game/cutscene`: `animation` and `activation` tracks now play in 3D timelines (`TimelineTarget.Scene3D`). Animation tracks move, rotate and scale the target `scene3d.Node` through `x`, `y`, `posZ`, `rotX`, `rotY`, `rotZ`, `scaleX`, `scaleY` and `scaleZ`, with the same `easeIn`, `easeOut` and `hold` handling as in 2D, and activation tracks set the node's `Visible` and call `OnActivation` on each change, after `Seek` and during `Update`; before, both were accepted and silently did nothing (#3085).
