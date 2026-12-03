# Agent Note: Game UI pointer filters, tooltips, and drag and drop

Status: implemented

## Problem

## Decision

Game UI exposes pointer propagation as an explicit `PointerFilter`, with screen parsing for `stop`, `pass`, and `ignore`. Tooltip timing and drag-and-drop are deterministic state machines that callers advance and render, so they remain independent of platform pointer APIs and are safe to replay in tests.

`Custom`, `Panel`, and screen containers carry the filter and controller hooks. A screen with an invalid filter is rejected during parsing or building rather than silently falling back.

## Alternatives considered

Pointer behavior was not embedded in each platform event handler because that would duplicate propagation rules and make touch, mouse, and gamepad-pointer behavior diverge. Tooltip rendering was not coupled to localization or a global overlay because games already own their popup and translation policies.

## Consequences

Screen files can reject invalid pointer filters at load time, and game code can reuse the same drag and tooltip state machines across pointer devices. Rendering and localization remain caller-owned, so games must connect `Tooltip.Content` to their own translated widget and overlay. Existing widgets keep stop-on-hit behavior when no filter is authored.
