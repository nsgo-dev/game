# Agent Note: Shell2D app-shell template

Status: implemented

## Problem

Every template owned the whole window: `Root` mounted one game and started a `game.Loop`, and settings, where a template had them, were a `gameui.SettingsMenu` overlay inside the game. No template showed an ordinary NSGo app, built from `base.Nav` and NSGo's `ui` controls, with a game as one of its pages (#3355). Teams adding a game to an existing app had to rediscover how the loop, the mixer and the settings store behave when the game is one route of a navigation stack.

## Decision

`template/shell2d` is Comet Catch: Home, Settings, Stats and Credits as `base.Nav` pages of `ui` controls, and a dodge-and-collect arcade game as the play route.

- The play page pauses itself while covered. A page pushed over it leaves its scope mounted and the window in the foreground, so `Loop.Run` keeps running; an effect compares the route's place in the stack (`depth` from `Nav.Stack`) with `Nav.Depth` and calls `Loop.SetPaused`. `Loop.OnPause` pauses the `sound.Mixer` and resets `input.Actions` on resume. `Loop.PauseOnLeave` is not used: it follows the window's lifecycle and is sticky by design.
- Leaving the route disposes its scope, which stops the loop; a scope cleanup and `Loop.OnLeave` keep an unfinished run in a `save.Store` slot (`run`), which Home offers as Continue. A finished run updates the `stats` slot and removes `run`.
- The mixer, the actions, the `save.DefaultSettingsStore`, the `a11y.Assist` and the `l10n.Localizer` live at the app's root, not the play page, so the Settings page pushed over the game writes the same objects the game reads. `shell.change` is the one path for a settings change: copy, `save.Apply` to `SettingsTargets`, store, save.
- Bindings apply with `gameui.ApplyBindingsToActions(..., preserveRegions=false)`: rebinding takes a token from any other action, and with regions preserved an action left without tokens would keep its old bindings.
- Controllers navigate pages with `gamepad.EnableFocusNavigation`; the play page holds `gamepad.CaptureInput` while a run is on and on top, and the Controls tab holds it while waiting for a controller binding. A wait ignores what is held when it arms on the next frame, so the Return or South that pressed a binding's button does not bind itself.
- The game's tuning is `data/tuning.yaml`, not `data/game.yaml` as the issue proposed: every template's `.gitattributes` routes the basename `game.yaml` at any depth to the project merge driver.

## Alternatives considered

### Reuse `gameui.SettingsMenu` for the Settings page

It drives the same store and has rebinding, but it is the game's in-canvas menu with its own look and input handling; the template exists to show NSGo's own controls driving that store, with the game unaware of which UI wrote it.

### Own the mixer and actions in the play page

Simpler lifetimes, but a Settings page pushed over the game would need a channel to the page's objects, and a change made with no game mounted would have nothing to apply to until the next run read the store again.

## Consequences

`game new -template shell2d` creates the app; `docs/{en,zh}/template-shell2d.md` describe the lifecycle and how to move the play route into another app. Native-only behavior (keyboard focus activation order against `core.KeysDown`, system headers on phones) is covered by headless `nsgotest` runs only.
