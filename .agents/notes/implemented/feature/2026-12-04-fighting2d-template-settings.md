# Agent Note: Settings, first-launch prompt and captions in the fighting2d template

Status: implemented

## Problem

#1783 asks for the settings menu, the first-launch accessibility prompt and captions in every template. `shmup2d` carries them ([shmup2d note](2026-12-03-shmup2d-template-settings.md)), but its `settings.go` assumes one player reading one `input.Actions`. `fighting2d` has two local players coordinated by `input.Players`, each with its own `input.Actions` that game.yaml binds in full, actions prefixed `p1_` and `p2_` that share controller buttons, and a disconnect policy that pauses a versus fight. Copying the shmup wiring as is would rebind only one player, mark both players' shared buttons as conflicts, and let the button that opens the menu act inside it.

## Decision

`fighting2d/settings.go` follows the shmup2d pattern (one `save.DefaultSettingsStore` under `fighting2d.settings` shared by `gameui.SettingsMenu`, `gameui.FirstLaunchSettings` and `a11y.NewAssistFromSettings`, `AutoSave`, the saved file applied before the title screen) and adapts it to two players:

- `SettingsTargets.ApplyBindings` applies the bindings to both players' `Actions`, since each holds the whole input map and `input.Players` filters devices per player. Defaults are read from player 1's `Actions`, which game.yaml bound identically.
- `rebindable` puts each player's actions in a conflict group of its own (`p1`, `p2`), because both players use the same controller buttons on different controllers; `pause` and the new `settings` action form a third group.
- `input.Players.Reset` drops its last controller snapshot, so `openSettingsTab` takes `Players.Gamepads()` before resetting the controls and hands it to `SettingsMenu.SyncGamepad`; otherwise the held Back button would read as a new press in the menu.
- While the menu is open, `update` steps the controls (so controller assignment and the disconnect policy keep running) and then only the menu, and returns. The fight under a pause menu does not step, and captions advance only on the fight and result screens.
- On the title screen, the first-launch prompt takes either player's Start or Light as Continue and the settings action as More options. No sound plays before a match starts, so nothing is heard before the prompt closes.
- The round bell, the fight call, a combo and a knockout are captioned through `CaptionTrack.ShowSFX`; hits and blocks repeat too often and are left uncaptioned.

Like shmup2d, the template uses only the APIs of the game commit its `go.mod.tmpl` pins (`844783a8ced6`), so it feeds `CaptionTrack` itself rather than through `a11y.BindSoundCaptions`.

## Alternatives considered

- **One conflict group for every action**: rejected; `p1_light` and `p2_light` both default to the controllers' West and South buttons, so the menu would report conflicts on a fresh install and swap bindings away from the second player.
- **Rebinding only player 1 and copying to player 2 on start**: rejected; a binding changed in the menu during a session would reach player 2 only after a relaunch.
- **Reduce Flashes for hit sparks**: not done; the sparks are small and short, not the full-screen flashes the setting is for.

## Consequences

- A `fighting2d` game opens on the accessibility prompt, has captions on unless the player turns them off, and reaches every settings tab from the title and pause screens by keyboard, controller and touch. `settings_test.go` checks the prompt, both entry points with each input, a volume and rebound keys kept across a relaunch for both players, and captions.
- Every test that starts the game passes the prompt first (`startGame`); `launch` starts it as a first launch.
- game.yaml gains a `settings` action (O, controller Back).
- `gameui.SettingsMenu` checks conflicts per action group, not per device, so the groups that let both players keep the same controller buttons also let a keyboard key be bound to both players, or to a player and `pause` or `settings`, without a conflict; that key then acts for each. Catching it needs a conflict scope per device in `gameui`, which a template can use only once it pins a game commit that has one.
- A controller connected after a CPU fight has started is not assigned to a player (`TestMidMatchControllerConnectDoesNotStealSlot`), so it cannot open the settings from the pause menu until the next title screen; the keyboard and touch still can.
- The other templates still lack the wiring (#1783).
