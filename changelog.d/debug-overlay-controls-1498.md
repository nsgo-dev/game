### Added

- `game/pkg/tooling/gamedebug`: an overlay that wraps a loop binds F8 (and Pause/Break in a browser), F10, `-`, and `=`/`Shift+=` keys and carries Pause/Resume, Step, Slower and Faster buttons for pause, single-step and a 1/8 to 4x time scale, and its console gains `pause`, `step [n]` and `timescale <x>` built-in commands (#1498).
- `examples/caverun` and the starter template attach the debug overlay and console; the template also shows a `speed` tunable and a `reset` command (#1498).
