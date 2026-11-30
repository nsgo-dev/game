# Agent Note: Single-player controller loss policy on Actions

Status: implemented

## Problem

The [controller lifecycle callbacks](2026-11-30-controller-disconnect-1568.md) report each missing controller ID. A single-player game still needs to tell whether the player last used that controller and decide when the controls are usable again. A disconnected idle controller should never interrupt keyboard play.

## Decision

`Actions.SetControllerLossPolicy` enables opt-in tracking of the last-used controller. A fresh button press or a bound stick axis crossing its dead zone selects a controller. New keyboard, mouse and touch input clear that selection. When the selected controller disappears and no other eligible controller is connected, `PausedByControllerLoss` requests a pause. The same ID returning clears it. The policy can also accept a fresh button press from another controller or a new keyboard press.

The policy observes genuine controller snapshots and leaves the prior controller lifecycle callbacks intact. Resetting held input preserves the device selection, and ending a device watch clears it. With `Wake` configured, a neutral controller's disappearance or return can wake an on-demand loop. A game keeps polling `Step` and gates game simulation and reconnect UI on the pause state.

[Players disconnect policy](2026-11-24-input-controller-disconnect-reconnect.md) owns explicit multiplayer controller assignments. Both policies use the same pressed-button mask to recognize a fresh button press. `Actions` keeps its any-controller and combined keyboard/pointer routing.

## Alternatives considered

Using `Players` for one player supplies controller assignment and can even keep polling a stopped loop. An `Actions` game can already read every controller and combine device inputs, so requiring assignment for loss handling would change normal gameplay input routing.

Setting `Loop.Paused` directly lets the engine stop updating on loss. In that arrangement the usual `Step` call stops too, so recovery would need a separate input poller and pause owner. A queried pause state lets the game combine controller loss with its existing menu and lifecycle pauses.

## Consequences

Single-player games can pause for the controller they were using while leaving raw lifecycle events available for other uses. Each game wires the pause state into its update and UI. The new tests cover the live controller and keyboard watch paths and the wake-up of idle input on disconnect and reconnect.
