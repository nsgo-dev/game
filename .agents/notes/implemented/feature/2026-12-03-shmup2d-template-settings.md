# Agent Note: Settings, first-launch prompt and captions in the shmup2d template

Status: implemented

## Problem

No template wired `gameui.SettingsMenu`, `gameui.FirstLaunchSettings` or `a11y.Assist`, so a game started with `game new` gave the player no way to turn on captions, scale text, reduce flashes, rebind keys or change volumes, and captions started off (#1783). Sixteen templates plus the default one each need the wiring, and each template builds against the game module its `go.mod.tmpl` pins, not this checkout, so a template can only use what that pinned commit has.

## Decision

`shmup2d` is the first template to carry the whole path, in a `settings.go` the other templates copy and adapt:

- One `save.DefaultSettingsStore` under the storage key `shmup.settings` backs the settings menu, the first-launch prompt and `a11y.NewAssistFromSettings`. `SettingsTargets.ApplyAccessibility` forwards to `Assist.ApplySettings`, so captions and the bomb flash read what the menu shows.
- The menu's defaults come from what the game already declares: game.yaml's bus volumes (read back through the mixer), its viewport mode and the input map's bindings, formatted with `gameui.FormatBindingToken` from `input.Actions.Bindings`. `rebindable` lists the actions the Controls tab offers, with labels and conflict groups. `HideResolution` is set because the default resolutions are landscape and the playfield is portrait.
- The menu saves each change (`AutoSave`), so Back never loses a choice, and a saved file is applied before the title screen, before any sound.
- A new `settings` action (O, the controller's Back button) and Settings buttons on the title and pause menus open the menu. While it is open, `update` steps only the menu with the controllers, and opening or closing it calls `input.Actions.Reset`, so the key or button that opened or closed it never reaches the screen underneath; a run paused under it stays paused.
- `FirstLaunchSettings.View` is mounted over the title screen, whose menu is hidden until the prompt closes. The title scene maps confirm or fire to Continue and the settings action to More options, so the prompt closes in one action from the keyboard, a controller or touch. More options completes the prompt before opening the Accessibility tab, so the prompt never returns once the player has seen the settings. The stage music starts only with a run, so nothing plays before the prompt closes.
- Each cue in `audio.go` carries its caption text; `sounds.play` shows it through `CaptionTrack.ShowSFX`, and `a11y.CaptionsView` with the shared `Assist` decides whether captions show and how. Only sounds that carry meaning are captioned (bomb, power-up, lost life, boss phase); shots, hits and explosions repeat several times a second and would flood the two-line caption area.
- Reduce Flashes caps the bomb's full-screen white-out at an alpha of 0.2.

The template uses only APIs present in the game commit its `go.mod.tmpl` pins (`844783a8ced6`). The mixer caption hook (`a11y.BindSoundCaptions`, #1774) and the `postfx` flash limiter (#1775) landed after that pin, so the template feeds `CaptionTrack` itself and dims its own flash; once a later pin has them, those two pieces can move onto the library.

## Alternatives considered

- **A reusable overlay component in `gameui` that bundles the store, menu, first-launch prompt and input wiring**: each template would need a few lines instead of a `settings.go`. Not done in this change because a template can only call it after a release that contains it is pinned, which would leave the first template slice unable to merge on its own; templates are also starter code a game owns, so a readable `settings.go` it can change is the issue's own proposal.
- **Wiring every template in one change**: the issue's full scope. Rejected for one pull request: seventeen templates, each with its own screens, inputs and embedded copy under `internal/gamecli/_templates/projects`, would be unreviewable. `shmup2d` covers every part of the path (title, pause, sounds, a full-screen flash) so the rest copy a tested pattern.
- **Captioning every cue**: rejected; per-shot captions would push meaningful ones out of the two-line limit.
- **Leaving the menu's Save button as the only way to persist**: rejected; a player who changes a setting and presses Back would lose it, and the Game Accessibility Guidelines ask that settings are saved.

## Consequences

- A `shmup2d` game opens on the accessibility prompt, has captions on unless the player turns them off, and reaches every settings tab from the title and pause screens by keyboard, controller and touch. Tests in `settings_test.go` check the prompt, both entry points with each input, captions, Reduce Flashes and a setting kept across a relaunch through `nsgotest.Storage`.
- Every test that starts the game now passes the prompt first (`startGame`), and `launch` starts it as a first launch.
- game.yaml gains a `settings` action, which projects made before this change do not have.
- The remaining templates still lack the wiring (#1783), and the first-launch prompt still only describes captions, text size and reduced motion instead of offering toggles for them, which needs a library change to `gameui.FirstLaunchSettings`.
- Related: [First-launch accessibility settings](2026-11-28-first-launch-accessibility-settings.md), [Template accessibility refresh contract](2026-11-28-template-accessibility-refresh.md).
