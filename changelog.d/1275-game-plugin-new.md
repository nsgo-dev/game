### Added

- `game/cmd/game`: add `game plugin new <name>` (with `-module`, `-kind both|runtime|editor|mod` and `-dir`) to scaffold a Go plugin module whose runtime entry registers a component, whose editor entry adds a panel and a command, whose `plugin.yaml` declares the current minor release series as its `engine`, and whose tests open a fixture project through the editor and keep `contributes` in step with the code; `-kind mod` writes a script mod as `game mod new` does, and a non-empty directory is refused (#1275).
