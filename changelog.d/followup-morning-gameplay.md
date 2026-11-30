### Fixed

- `sceneformat`: `StepEightDirection` accelerates and decelerates at the configured rates along the movement direction, instead of decaying the speed by a step-rate-dependent factor and accelerating diagonals 1.41 times faster.
- `battle`: `EvaluateFormula` refuses non-finite literals and results outside the int32 range, which converted to different damage on different architectures, and a fighter defeated by a state takes no further state damage that turn.
- `tooling/assets`: `Layout` sorts every package's files by path without reordering the caller's groups, and refuses a subpackage named `main`.
- `input`: `PromptForBindings` shows a gamepad player the glyph of their bound button even when the table has a keyboard prompt for the action, and `PromptFor` takes a `*DeviceTracker` again instead of `...any`.
- `stats`: `Validate` refuses effect kinds that contradict their `steps` or `period`, and empty or repeated `grantTags` and `immuneTo` entries.
- `tags`: `Container.Has` and `Query` match a parent tag against the child tags a container holds, and no longer match a child query against a held parent.
- `pathfind3d`: `NavAgentGroup.StepWithVelocities` applies the group's replan budget and stagger and advances its step counters, as `Step` does.
