# Tap2D Template

Tap2D is a portrait one-touch endless game for phones, browsers and mini-game shells. Tap the arena to move the player to the next lane and keep clear of the moving obstacles. The run has no loading screen between attempts, and the best score is stored with `save.Store`.

## Controls

- Tap or click anywhere in the arena.
- Press Space or Enter.
- Press the south face button on a gamepad.
- After a run ends, tap, press Space, Enter or the south button, or select Retry to start the next one.

## Files

- `data/difficulty.yaml` is versioned, strict YAML for the starting speed, score ramp, obstacle gap and obstacle width.
- `difficulty.go` loads and validates that data with unknown fields refused.
- `run.go` contains deterministic, clock-driven run rules that can be tested without a window.
- `game.go` binds the run to a fixed-step `game.Loop`, a full-screen touch canvas, a native score HUD and `save.Store`.
- `game_test.go` tests score and retry behavior, difficulty ramping, obstacle motion and canvas output.

Debug the game's Go code with [Delve](https://github.com/go-delve/delve) (`dlv` on `PATH`):

```sh
go tool nsgo dev -target native -debug
```

Attach from VS Code with the `Attach to game` configuration in `.vscode/launch.json`, replacing `40000` with the port in Delve's `API server listening at` line, or from GoLand with a **Go Remote** configuration at the same host and port.

Run the headless tests with `go tool nsgo test ./...`, or launch the template with `go tool nsgo dev`. Replace the procedural rectangles in `game.go` with the game's art and connect an ad or analytics service at the `tapGame` hooks when those platform packages are available.
