# Agent Note: Import glTF punctual lights into scene models

Status: implemented

## Problem

glTF assets can carry `KHR_lights_punctual` lights, but the loader discarded the root light definitions and node references. Scene model builds therefore could not reuse lights authored with a model.

## Decision

The glTF loader parses punctual lights with spec defaults and validates light types, numeric ranges, spot cone angles, and node references. Scene files opt in with `modelLights`, with `modelLightIntensity` providing a non-negative multiplier. Imported lights attach to the built glTF nodes and use the existing scene light rig.

## Alternatives considered

Keeping model lights disabled preserves existing output, but leaves model-authored lighting unavailable. Enabling lights for every model would change existing scenes, so importing remains explicit.

## Consequences

Existing scenes retain their lighting. Opted-in models gain directional, point, and spot lights that follow model node transforms. Model-light colors are converted from glTF linear RGB to the scene light's CSS color representation, which clamps HDR channel values to display range.
