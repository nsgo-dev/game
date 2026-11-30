# Agent Note: gametest photosensitivity analyzer

Status: implemented

## Problem

Flash limiting protects runtime effects, but test suites had no deterministic way to detect a synthetic strobe or a high-contrast stripe pattern in rendered frames before release.

## Decision

`gametest.AnalyzePhotosensitivity` accepts a frame sequence and optional frame rate. It reports more than three flashes in any one second, where a flash is a pair of opposing changes of at least 0.1 in the frame's mean relative luminance (sRGB decoded to linear light) with the darker state below 0.8, as the guideline defines it, and frame-local high-contrast stripe coverage. Changes are measured from the current extreme, so a fade that keeps going one way is one change. The first version counted single changes, which failed a 2 Hz strobe, and averaged gamma-encoded values; the follow-up to the merge train corrected both. Saturated red flashes and the 20% screen-area rule are not checked yet: the analyzer averages the whole frame. The analyzer is pure and does not depend on wall-clock state, so synthetic sequences can be tested reliably.

## Alternatives considered

Checking only runtime `postfx.Flash` calls misses flashes baked into sprites, video, or custom drawing. A recorder-specific command would duplicate the image analysis and leave ordinary rendered-frame tests uncovered.

## Consequences

Games can add a photosensitivity assertion to frame-based tests and receive a failure kind and frame range. This slice does not yet wire replay files or a `game check flashes` command into the CLI.
