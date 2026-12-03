# Agent Note: Scene light shadow settings

Status: implemented

## Problem

Scene light documents exposed only a boolean shadow toggle, leaving bias, opacity, softness, cascade distance and projector texture choices outside the text scene format.

## Decision

`sceneformat.LightDoc` now carries nested `ShadowSettings` and `FadeSettings` values plus a project-relative `Projector` path. Validation rejects negative or non-finite values, limits cascades to four, and checks projector paths before rendering code consumes the document.

## Alternatives considered

- Adding separate top-level fields would flatten related settings and make future shadow atlas options harder to evolve.
- Deferring validation to GPU constructors would allow malformed scene files to pass `game check` and fail only at runtime.

## Consequences

Scene files can express the shadow controls needed by future atlas, cascade and projector implementations. This slice updates the format and validation only. Shadow resource allocation and shader sampling remain follow-up work; `scenemodel` reads `bias`, `normalBias`, `opacity` and `maxDistance` since [scenemodel shadow settings](../feature/2026-12-04-scenemodel-shadow-settings-3084.md).
