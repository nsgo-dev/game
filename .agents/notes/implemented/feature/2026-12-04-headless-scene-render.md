# Agent Note: Headless 3D scene rendering

Status: implemented

## Problem

3D scene files could be rendered only through tests or an open editor. Agents and CI could not inspect scene edits from the shell.

## Decision

The `scenemodel.RenderImage` helper builds a resolved scene and renders it with NSGo's deterministic software GPU. The `game render` command parses a scene relative to the project directory, selects its active or named camera, and writes a PNG with explicit size, shading and MSAA options. The command keeps rendering in the library so other headless callers can share the same path. The frame follows the editor viewport's order: it sets the viewport to the output size, records the shadow pass before the main pass, and clears to the scene's `sky: color` when it has one, so a render matches what the editor shows. The renderer is created with `RendererOptions.SampleCount` equal to `-msaa`, because a pipeline whose sample count differs from the pass draws nothing. `render_image_test.go` pins this by comparing `RenderImage` byte for byte with the shadowed, sky-cleared reference render the environment tests use.

## Alternatives considered

Using the editor viewport would require a project window and platform GPU, which violates the headless command contract. Encoding a video directly would add a media dependency, so the command writes PNG frames for callers to process.

## Consequences

Scene rendering is available in CI on every supported host and produces stable PNG output. Timeline frame sequences and movie manifests remain follow-up work.
