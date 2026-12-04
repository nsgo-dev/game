# Agent Note: MCP 3D shaded software screenshot preview

Status: implemented

## Problem

`game3d_screenshot` only produced a wireframe when a game did not provide `CaptureFrame`, so material and lighting edits could not be visually checked in headless runs.

## Decision

When `Config.Built` is available and `CaptureFrame` is nil, the screenshot handler renders the built scene through a cached `gpu.SoftwareRenderer` and `scenemodel.Renderer`, using the active camera and scene lighting. The existing `render3d.DebugDraw` output remains an overlay and is used as the fallback when no built scene is configured. The software frame is drawn through the same sanitized camera as the overlays and is cleared to `ScreenshotBackground` (dark slate `#0d1322` when zero) unless the scene has a colour sky. The response includes `source` with `capture`, `software`, or `wireframe`.

The `wireframe` overlay keeps its pre-existing default: on whenever `CaptureFrame` is nil, so it also draws over the shaded software frame unless the caller passes `"wireframe": false`. Issue #3076 proposed defaulting it to off on the shaded path; that would silently change the output of every existing `game3d_screenshot {}` call on games that configure `Built`, so the default stays and is documented in `docs/en/mcp.md` and `docs/zh/mcp.md` until the owner decides otherwise.

## Alternatives considered

1. Keep wireframe-only output. Rejected because it cannot show materials, lighting, shadows, or occlusion changes.
2. Require every game to implement `CaptureFrame`. Rejected because headless and CI callers need a deterministic renderer without a window or GPU readback hook.

## Consequences

Software previews allocate and retain one renderer per binding, rebuilding when the built scene or its material and light signature changes, and resizing the software target when dimensions change. The first render can compile software pipelines, while later screenshots reuse them. Capture hooks and wireframe-only configurations preserve their existing behavior.

## Verification

`go tool nsgo test ./pkg/mcp/mcp3d` passes, including `TestScreenshotSoftwarePreviewShadesBuiltScene` (a lit sphere whose shaded pixels change when its material colour or the light intensity changes, the default background, the wireframe overlay over the shaded frame, and a resize) and `TestScreenshotSoftwarePreviewUsesSanitizedCamera` (a NaN field of view renders the same frame as the sanitized 60-degree camera; it fails when the raw camera is passed). Documentation and changelog entries describe the new source field and fallback behavior.
