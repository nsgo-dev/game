# Agent Note: Shadow map fit and renderer diagnostics

Status: implemented

## Problem

Directional shadow fitting returned only a projection matrix, so tools could not report the world-space frustum width or texel size without copying the fitting formula. `scenemodel.Renderer` also kept the directional, spot, and point shadow activation state private even though it writes those flags into the environment uniforms each prepared frame.

## Decision

`DirectionalShadowConfig.FitExtent` shares the validation and fitting path used by `FitBounds` and returns the fitted world-space width. `scenemodel.Renderer.ShadowInfo` exposes a snapshot after each `Prepare` or `PrepareScene`, with active state and resolution for all three map types and fitted width plus world-space texel size for the directional map. The renderer records the extent only after `UpdateBounds` succeeds, so diagnostics describe the uniforms that were actually written.

## Alternatives considered

- Recovering width from the projection matrix was rejected because it couples callers to matrix layout and loses the direct fitting contract.
- Adding shadow fields to `render3d.RenderStats` was rejected because those stats aggregate queue and GPU telemetry, while shadow activation belongs to the scene renderer's prepared-frame state.

## Consequences

Tools can report shadow quality and active map usage without duplicating internal fitting math. Spot and point diagnostics expose their configured face resolution, while directional diagnostics expose world units per texel. The directional extent is recomputed with the same pure fitting routine as `UpdateBounds`, adding no GPU work.

## Verification

`pkg/render3d/shadow_test.go` checks `FitExtent` against the projection matrix width with and without texel snapping. `pkg/scenemodel/visibility_test.go` checks active directional diagnostics and the extent-to-resolution texel-size relationship. Both language documentation sets and a changelog fragment describe the APIs.
