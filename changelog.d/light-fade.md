### Added

- `pkg/scenemodel`: scene point and spot lights now apply their distance `fade` settings, measured from the frame's camera: intensity follows a smoothstep falloff, a light faded to 0 leaves the rig and cluster list, and a caster whose shadow has faded out gives its shadow slot to the next caster. `pkg/sceneformat` refuses a non-zero `fade` on a directional light (#3234).
