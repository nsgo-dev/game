# Agent Note: Racing and action template pause menus

Status: implemented

## Problem

The racing3d and action3d templates had no way to stop a run in progress: no pause action, no on-screen pause button and no menu. Escape, a controller's Start and touch did nothing in a level, and a focus loss or a controller disconnect left the simulation either running behind an unnoticed window or running without a way to stop it. The platformer template had just gained the same pause and was the reference.

## Decision

Both templates hold a paused signal and skip their simulation step while it is set, exactly as the platformer and the other real-time templates do. `game.yaml` binds `pause` to Escape, P and the controller's Start, and a native HUD button inside the safe area sets the same signal; a press on the button is a touch target too. The menu over the frozen view offers Resume and Restart, and Restart clears the pause.

`game.Loop.OnLeave` opens the menu when the window loses focus, the app goes to the background or the process is asked to quit, and the pause is sticky: returning to the foreground shows the menu until Resume is pressed. `input.Actions.SetControllerLossPolicy(Pause: true, ...)` pauses the same way when the active controller disappears; the menu is opened only on the transition into controller loss, so a controller that stays disconnected does not reopen a menu the player has resumed.

racing3d stops its race clock and ghost recorder because `Race.Step` is the only thing that advances them, and both templates ignore the player's controls for 30 fixed steps (half a second) after resuming, so a throttle, movement key or stick held from before the pause does not lurch the car or the hero. Neither template ships audio groups, so there is no `sound.Mixer` to pause in them.

## Alternatives considered

Pausing `game.Loop` itself with `SetPaused` and opening the menu from its `OnPause` is what the issue proposed, and it would stop the whole simulation instead of only the template's step. It was rejected for these templates because a paused loop does not call `Update`, so the keyboard and controller resume path would need a second input sampler outside `Update`. The obvious candidate, `Loop.PausedUpdate`, exists in this repository but not in the `game` version the templates pin in `go.mod.tmpl`, and CI builds every template against that pin; calling `Actions.Step` from `FrameTime` while paused would sample once per display frame rather than once per fixed step and change `JustPressed` timing. The manual pause keeps one input path and matches the already merged platformer decision.

## Consequences

The race clock and ghost recording stop while racing3d is paused, and resume from exactly the step they stopped on. Focus loss, backgrounding and controller loss now show the pause menu in all three templates. A future move of these templates onto loop pausing would need a pause-menu input path that the pinned `game` module supports.
