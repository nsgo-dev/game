# Agent Note: Input prompts in screen files

Status: implemented

## Problem

A screen authored in YAML needs the same live controller and keyboard hints as a HUD built in Go. Fixed labels drift when the player rebinds an action, changes input device, or enters a different input context.

## Decision

Screen version 1 accepts `prompt` with one `action` and an optional localized `label`, and `action_bar` with an ordered list of distinct `actions`. The screen owns the displayed order and action list so gameplay and menus can show different subsets of the same project action map. `game check` resolves each name against the owning project's `game.yaml`, and `game mv -text-key` follows `prompt.label` along with `textKey`.

The screen canvas refreshes the rendered prompts before it measures its widgets. It reads the live `Actions` and `DeviceTracker` through the existing [glyph-set lookup](2026-11-29-input-glyph-sets.md). The sprite resolver takes a glyph icon key and can return a frame from any atlas. When the frame is unavailable, the screen uses the readable prompt text. The regular UI boxes, labels and sprite rows provide layout and drawing. [Screen files](2026-11-25-gameui-screen-files-yaml.md) defines the surrounding document and validation rules.

`ScreenCheckOptions.PromptFallback` lets a caller supply the runtime binding prefix used when a prompt has no icon. The checker adds that measured prefix to fixed-width prompt overflow checks and leaves icon-backed prompts unchanged.

## Alternatives considered

Deriving the bar from all project bindings saves authors from writing an action list. A project also declares actions for other screens and contexts, so that approach would produce irrelevant entries and give authors no control of their order.

Refreshing only on device-change events avoids resolving prompts on steady frames. Rebinding, editing explicit overrides and context changes can all alter the displayed binding with the same active device. Reading before layout also keeps the measured width current.

## Consequences

Screens update on regular layout and draw calls, including through `BuiltScreen.Root`. Games provide their live input state and glyph table when they build the screen. Each layout resolves each declared prompt, and a sprite resolver should look up images in a loaded atlas.

The macOS captures use the actual Platformer template in a temporary scaffold with this checkout as its game module. The test adds the sample prompt overlay to the existing HUD, takes the original frame, rebinds `jump` to K, and supplies a DualSense activity event to the tracker for the last frame. The released template still uses its published module pin.
