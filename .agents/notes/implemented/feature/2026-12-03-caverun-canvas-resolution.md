# Agent Note: Cave Run draws its canvas at two pixels per virtual pixel

Status: implemented

## Problem

Cave Run's game canvas drew at the screen's density: a 960×540 window on a 2× Mac filled 1920×1080 pixels and a landscape iPhone at 3× filled 2532×1170 to show a 320×180 pixel-art scene. NSGo's Apple backends draw a canvas on the CPU, where filling pixels is most of the frame, so the 1000-firefly stress swarm held the display rate on Android and the web but not on an iPhone (21 fps on an A11 phone, #64). The upstream fix for Apple's `DrawAtlas` (nsgo-dev/nsgo#2525) together with `Canvas.ResolutionScale` at 1/3 was measured at 119–120 fps on an M4 Pro, against 79–89 fps with the scale alone.

## Decision

The game canvas sets `ResolutionScaleFunc` to `caveRun.canvasResolution` and `Sampling` to `core.ImageSamplingNearest`. `canvasResolution` returns the fraction of the screen's density (`Env.PixelRatio`) that draws `canvasPixelsPerGamePixel` (2) canvas pixels per side for each virtual pixel at the scale `effectiveViewport` lays the 320×180 canvas out at, using the larger of the two axis scales, and 1 where the screen has no more pixels per virtual pixel than that. It reads the game view's size from the `viewSize` signal, which `OnLayout` sets, and the pixel ratio from the environment, so a resize or a move to another screen changes the scale without running `Draw`.

The touch controls move from the game canvas to a canvas of their own, `touch-canvas`, laid absolutely over it at the screen's density with `PointerEvents: PointerEventsNone`. Touches keep reaching `input.TouchControls` and `input.Actions` through the game view's handlers, and the controls' canvas nodes keep their test IDs.

## Why two pixels and not one

Tiles, sprites and the bitmap text snap to whole virtual pixels, so one canvas pixel per virtual pixel would show them unchanged. Particles do not snap, and a phone's fractional scale (2.17 points per virtual pixel on an 844×390 iPhone) stretches each canvas pixel over an uneven 3 or 4 device pixels at two but 6 or 7 at one, so two keeps the picture as it was while filling about a ninth of the pixels on a 2× or 3× screen. It matches the 1/3 scale measured on the 2× Mac at 960×540.

## Alternatives considered

- Drive the scale from `quality.Selector`, as Starburst and the 2D templates do ([adaptive canvas resolution](2026-11-30-quality-canvas-resolution.md)). Its strength is one mechanism for every game, adapting to slow frames. A pixel-art scene has a resolution of its own that no tier improves on, so a fixed two pixels per virtual pixel loses nothing at any tier, and the selector would add presets, YAML and adaptation to a sample whose point is the 2D stack.
- Keep the touch controls in the game canvas. It keeps one canvas, but the controls are vector shapes in points, and at about one canvas pixel per point on a 3× phone they would stretch blocky with nearest sampling.
- A fixed `ResolutionScale` of 1/3. It is what was measured, but it is right only for a 2× screen at a 3× integer scale; it would draw fewer than one pixel per virtual pixel on a 1× screen and more than needed on a 3× phone.

## Consequences

A 2× Mac at 960×540 and a 3× landscape iPhone fill about a ninth of the pixels they filled before, which is the change the Apple backends' frame rate depends on; Android and the web, which already held 60 fps, do the same for less work. The letterbox's edge can land between canvas pixels and soften by one canvas pixel, which nearest sampling stretches to about three device pixels on a 3× screen. Each frame now runs two canvas drawings instead of one, the second only for the controls.

`TestGameCanvasDrawsTwoPixelsPerGamePixel` checks the scale through `nsgotest.App.CanvasScale` on a 2× desktop, a 3× phone and a 1× small window, that it follows a resize, that the canvas samples to the nearest pixel, and that the touch canvas stays at the screen's density; `TestTouchControlsDrawOnTheirOwnCanvas` checks the controls draw there and still take touches. The frame rates on physical iPhones, Windows and Linux are measured by hand and recorded in the example's README (#64).
