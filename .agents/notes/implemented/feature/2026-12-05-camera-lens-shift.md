# Agent Note: Camera lens shift

Status: implemented

## Problem

Scene cameras had symmetric projection windows only, so authored shots could not shift the image without rotating the camera.

## Decision

Projection matrices now support off-centre windows through `ShiftX` and `ShiftY`. Scene cameras and cutscene camera reconstruction copy the optional scene fields into the runtime projection.

## Alternatives considered

- Rotating or translating the camera changes perspective and does not preserve architectural verticals.
- Applying a post-render image offset would leave culling and picking inconsistent with the displayed frame.

## Consequences

Zero shifts preserve the previous symmetric matrices bit for bit. Non-zero shifts affect projection, frustum, picking, and all render paths that consume `Projection.Matrix`.
