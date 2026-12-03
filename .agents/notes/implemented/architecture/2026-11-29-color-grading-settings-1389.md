# Agent Note: Color grading and exposure scene settings

Status: implemented

## Problem

Scene environments had no text representation for color grading, LUT selection, adapted exposure or screen-space reflection controls.

## Decision

`EnvironmentDoc` carries nested `ColorAdjustDoc` (including `lutStrength`), `AutoExposureDoc` (including `enabled`) and `SSRDoc` (including `enabled` and `roughnessCutoff`) values. LUTs must use project-relative paths. Validation checks ordering, non-negative controls and finite-compatible ranges before renderer setup.

## Alternatives considered

- Keeping these values in renderer-only options would make scene previews and shipped scenes diverge.
- A free-form post-process map would prevent schema tooling from validating LUT paths and effect limits.

## Consequences

Scene files carry validated color, exposure and SSR intent that `scenemodel`, `refs`, `assetcheck`, `quality`, and `render3d` now consume directly; see [Render 3D color grading, 2D strip LUTs, auto exposure, and SSR](../../implemented/feature/2026-12-02-render3d-color-lut-autoexp-ssr.md).
