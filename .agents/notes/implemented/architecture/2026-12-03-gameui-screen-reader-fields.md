# Agent Note: Game UI screen-reader metadata

Status: implemented

## Problem

Canvas accessibility nodes already expose roles and actions, but screen-file authors had no way to provide names for icon-only controls or hide decorative nodes. The existing screen schema needed stable, validated metadata that survives parse and encode round trips.

## Decision

Screen files carry optional `a11yName`, `a11yDescription`, and `a11yHidden` fields. `AccessibleNodeForScreenNode` maps screen node types to stable semantic roles and falls back to the resolved `textKey` value when no explicit name is supplied.

Keeping metadata in the existing versioned YAML format lets the canvas and custom hosts use the same semantics.

## Consequences

Screen authors can name icon-only controls, add descriptions, and hide decorative nodes while hosts share one role mapping. Existing files remain byte-compatible because all fields are optional. The full platform canvas publication and announcement wiring remains in the existing CanvasNodes API.

## Alternatives considered

Names were not inferred from node IDs because IDs are implementation details and are often not localized. A separate accessibility sidecar was rejected because it would break screen-file round trips and fragment composition.
