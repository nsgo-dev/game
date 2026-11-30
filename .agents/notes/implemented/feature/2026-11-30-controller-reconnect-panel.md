# Agent Note: Controller reconnect panel

Status: implemented

## Problem

Games that wait on a controller disconnect still need a visible, accessible way to tell the player how to resume. The message depends on which replacement input each game accepts.

## Decision

`gameui.ControllerReconnectPanel` follows the game's recovery signal and renders a focusable alert on the same surface. The game continues sampling input and controls when the panel closes. The default message asks for the original controller. The game can supply localized copy and a glyph from its prompt table to describe other permitted recovery inputs.

The [controller lifecycle](2026-11-24-input-controller-disconnect-reconnect.md) and the single-player Actions policy in #2627 own detection and recovery. The panel accepts their resulting state without depending on a specific input owner.

## Alternatives considered

- Accept keyboard and gamepad events inside the panel. That would make a standalone continue action easy to wire, but the panel could accept input the game policy refuses or close while gameplay is still waiting.
- Present a platform modal. It would manage focus separately, but a modal takes key bindings outside its content out of the active keymap. An in-surface alert keeps the game's existing input handlers in place.

## Consequences

Games can reuse the panel's focus, styling, and localized text while keeping their recovery rules together. The game supplies and updates the visibility state and samples input while waiting. Screen-file and template integration remain separate.

## Verification

`go tool nsgo test ./pkg/gameui` checks default copy, accessible focus, reactive locale and glyph updates, the controller lifecycle, and keyboard input reaching the game's Actions while the panel has focus.
