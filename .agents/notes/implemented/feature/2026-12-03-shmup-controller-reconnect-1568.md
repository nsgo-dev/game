# Agent Note: Shmup controller reconnect handling

Status: implemented

## Problem

The shmup2d template read controller input but continued advancing its fixed-step simulation after the active controller disconnected. Players could lose a life while reconnecting, and the template had no localized recovery prompt.

## Decision

Configure `input.Actions` with `ControllerLossPolicy`, gate scene updates and pause mixer audio while `PausedByControllerLoss` is true during `phasePlaying`, and expose a localized `gameui.ControllerReconnectPanel` above the playfield. The update step that clears `controllerWaiting` returns before `scenes.Update` runs so recovery presses (`Start`, `Escape`) do not leak into gameplay or toggle manual pause. The generated gamecli template mirrors the source template so new projects receive the same behavior.

`ControllerLossPolicy` accepts only another controller or the keyboard, but the template is played by touch on phones: a player whose Bluetooth controller drops would have no way to continue. The reconnect panel is therefore wrapped in a full-screen pressable view (`controller-reconnect-resume`) whose tap or click calls `resumeFromControllerLoss`, which clears the pending loss by setting a zero policy and then the template policy again. `start()` calls the same function, so a loss left pending on the title or end screen (where the alert is hidden) does not greet a run started by touch or mouse. The tap is consumed by the overlay and never reaches the playfield drag.

## Alternatives considered

- Reusing the manual pause menu would hide the reason for the pause and would not be localized through the template string table.
- Stopping the whole loop would prevent controller reconnection polling, so only the fixed-step scene update is gated.
- Adding an `AcceptTouch` option to `ControllerLossPolicy` would fix every template at once, but changes a shared input contract; the template-level tap keeps the change local until platformer2d and fps3d need the same.
- Clearing the loss on any touch of the playfield would let a stray finger resume a run the player did not mean to resume; the tap lands only on the alert, which covers the playfield anyway.

## Consequences

The template pauses simulation and sound deterministically on controller loss, resumes on reconnection or permitted recovery input while preserving manual pause state, and includes regression tests covering keyboard fallback, replacement-controller recovery, manual pause preservation, sound pause state, tap-to-resume, a loss left pending on the title screen, and localized `zh-CN` panel state.
