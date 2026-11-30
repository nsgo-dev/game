# Agent Note: Screen-file controller reconnect overlay

Status: implemented

## Problem

Games that author HUDs in screen files need a place for their reconnect text keys and prompt action. The existing reconnect panel is a native accessible alert, and the game owns its recovery rules.

## Decision

A screen may declare one top-level `controller_reconnect` node with optional `titleKey`, `messageKey`, and `promptAction`. `ScreenDoc.ControllerReconnectPanel` mounts the [existing native panel](2026-11-30-controller-reconnect-panel.md) with the game's visibility, localization, and prompt callbacks. A native panel covers its host view and takes its styling from the game UI theme. The application can keep drawing ordinary screen widgets through `BuildScreen`.

The version 1 schema accepts the additive node type. Localization diagnostics and key renames follow both new string references.

## Alternatives considered

- Draw another reconnect panel on the screen canvas. This would require a second layout and accessibility implementation.
- Store the panel directly on the screen document as a new root property. This would place the overlay outside the node list and its existing ID and reference validation.

## Consequences

The game mounts the native overlay after its canvas and drives its pause state. The canvas preview continues to draw the screen's ordinary widgets. The template integration can take this node when the module version containing it is available.

## Verification

Tests cover the canonical YAML round trip, schema validation, field diagnostics, localization-key renaming, reactive visibility and text in the native panel, and the prompt action.
