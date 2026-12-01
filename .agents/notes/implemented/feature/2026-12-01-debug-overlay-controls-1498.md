# Agent Note: Debug overlay pause, step and time-scale controls

Status: implemented

## Problem

`gamedebug.Overlay` exposed `SetPaused`, `Step` and `SetTimeScale`, but no key, panel button or console command reached them, and no example or template constructed the overlay or console at all ([#1498](https://github.com/nsgo-dev/game/issues/1498)). A person at the keyboard could only drive the loop through the MCP server, so pause, frame-step and slow motion — the first tools for debugging physics, animation and hit timing — were undiscoverable, and a regression in `Overlay.View`, `WrapLoop` or the web build would go unnoticed because no shipped project used them.

## Decision

`WrapLoop` records the loop and gives it to the console attached through `Options.Console` (`Console.AttachLoop`). Mounting `Overlay.View(cx)` binds default keys on that scope: `F8` (and the Pause/Break key, named `pause` in a browser) toggles `Loop.SetPaused`, `F10` queues `Loop.StepOnce` only while the loop is paused, `-` halves and `=` or `Shift+=` doubles the loop's `TimeScale` clamped to [1/8, 4]. `Options.PauseKey`, `StepKey`, `SlowerKey` and `FasterKey` rebind them, and a rebound key replaces the defaults. The keys bind only after a loop is wrapped: an overlay mounted before `WrapLoop` takes no keys from the game, and `WrapLoop` called after `Attach` binds them then.

The overlay panel shows `Paused` or `Running` with the current effective scale, and carries `Pause`/`Resume`, `Step`, `Slower` and `Faster` buttons. The panel is `PointerEventsBoxNone`: its background and text pass presses through to the game, while the buttons take them, so touch and mouse drive the same controls. The panel refreshes on recorded frames, which keeps the state readout current even while the loop is paused, because a paused `Loop` still draws and records. Both builds expose the same `Overlay` API: `Paused` and `TogglePause` have zero-cost stubs in the release build, which return false and do nothing, so a game can read or toggle the overlay's pause state under `-tags release` without failing to link.

`Console.AttachLoop` registers `pause [on|off|toggle]`, `step [n]` and `timescale [x]` as built-ins that call the same `Loop` methods. `step` refuses while the loop runs because `Loop.Step` queues steps for the next display frame; `timescale` prints the effective scale when called without an argument and treats `0` as the 1x default. The commands carry `Builtin: true` in `CommandInfo`, so `Commands`, `help` and tab completion treat them like `clear` and `set`.

Cave Run and the starter template construct the overlay and console and mount `debug.View(cx)`. The template also registers a `speed` tunable on the orb's movement and a `reset` command as the worked example; its `game new` copy under `internal/gamecli/_templates/projects/starter` stays byte-identical.

## Alternatives considered

- Binding the keys in `WrapLoop` was rejected because `WrapLoop` takes no scope, and a key binding must be owned by the scope whose death removes it.
- Binding the keys unconditionally in `Attach` was rejected: it would consume `-`, `F10` and `Pause` from a game whose overlay had no wrapped loop, silently breaking the game's own controls. The delayed binding keeps an unwrapped overlay inert.
- Binding only `pause` and `Shift+=` was rejected: NSGo names the Pause/Break key `pause` only in a browser, so on native macOS, Windows and Linux the pause binding never fired, and a browser reports Shift+Equal as the `+` key with Shift held, whose normalized name `shift++` no binding string can express, so the faster binding never fired on the web. F8 is named on every target, and the unshifted `=` is named on every target, so each action binds both its desktop and browser names. A game that rebinds `PauseKey` or `FasterKey` chooses one key and does not inherit the fallbacks.
- Keeping the panel `PointerEventsNone` and putting the buttons in a separate overlay was rejected: the controls belong in the panel, and `BoxNone` gives both pass-through and pressable children without a second coordinate space.
- Registering the console commands through `RegisterCommand` from `WrapLoop` was rejected because they would show as user commands (`Builtin: false`); a dedicated `AttachLoop` keeps the built-in contract and lets a game attach the console to a loop without the overlay.
- Letting `step` run while the loop runs was rejected: `Loop.Step` queues updates for the next display frame, so stepping during play would add a one-frame burst rather than a single debug step. Refusing with "pause the loop before stepping" keeps the contract honest.

## Consequences

Pause, frame-step and slow motion are reachable from the keyboard, the panel and the console in development builds, and release builds strip the keys, panel, console and commands because `New`, `Attach`, `WrapLoop` and `AttachLoop` are stubs there — the release-tag test in [Exclude debug monitor tests from release builds](../testing/2026-11-29-gamedebug-release-tests.md) now also presses the control keys and asserts the loop is untouched. Games that want different keys pass `Options.*Key`; games that want no console simply leave `Options.Console` nil, and the loop keys still work. The release stub now carries `Paused` and `TogglePause` as well, so a game can read or toggle the overlay's pause state in every build. The step and time scale semantics are covered by `nsgotest` tests in `pkg/tooling/gamedebug`, the panel's press-through contract and buttons by its own test, Cave Run by a test that F3 mounts the overlay and console, and the starter template by its existing tests.

This supersedes the deferral recorded in [Debug overlay loop controls](2026-11-29-debug-overlay-controls.md): that note's `SetPaused`, `Step` and `SetTimeScale` methods still stand, but the panel and key bindings it left as follow-up work are now in the package rather than in each game's view.
