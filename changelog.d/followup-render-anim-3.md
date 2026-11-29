### Fixed

- `game/render3d`: `Mesh.GenerateTangents` builds tangents along the UV direction with handedness in `W` instead of an arbitrary axis, and `Mesh.Validate` refuses non-finite tangents and second UVs (#1395).
- `game/render3d`: `GPUTimer.NextFrame` clears the pass ledger instead of keeping every pass ever timed, and a zero `GPUTimer` no longer panics in `Begin` (#1439).
- `game/skeletal`: animation events are read from and written to `.skel.yaml` (`events: [{time, name}]`), and a looping animation fires its events on every pass, including those crossed when playback wraps and events at time 0 (#1409).
- `game/skeletal`: `MeshAttachment.Validate` refuses non-finite vertices and UVs (#1410).
- `game/tilemap`: `Camera.InterpolatedPose` turns along the shortest arc, so a rotation that crosses ±π no longer spins the long way round between fixed steps (#1380).
