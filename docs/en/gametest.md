# gametest

`game/gametest` rasterizes recorded `core.DrawOp` slices without a window or GPU, compares rendered frames against golden PNG fixtures, generates visual diff images, and extracts drawn image rectangles for structural assertions. [Testing games](testing.md) shows where these checks fit beside world, replay and playtest tests.

```go
import "github.com/nsgo-dev/game/pkg/gametest"
```

## Software rendering and golden checks

`RenderOps(width, height, ops, opts...)` replays recorded `core.DrawOp` operations—transforms, alpha, fills, strokes, rounded rects, arcs, ellipses, dashed lines, polygon paths, bitmap text, clears, images and `DrawAtlas`—into a deterministic premultiplied `*image.RGBA`. Source-over and additive `CompositeLighter` blending are supported. Other composite modes use source-over until the software rasterizer implements them. Bitmap `FillText` and `StrokeText` use the recorded alignment and baseline offsets.

`AssertGolden(t, name, got)` compares `got` against `testdata/golden/<name>.png` (and `AssertOpsGolden` combines `RenderOps` with `AssertGolden`). `AssertGoldenAt(t, goldenPath, got)` compares against any path, and `CompareGolden(got, goldenPath, update)` returns the diff image and mismatch count directly.

Before pixel-by-pixel comparison, `CompareGolden` round-trips `got` through PNG encoding and decoding so comparison runs in the non-premultiplied color space stored on disk. Premultiplied `*image.RGBA` frames with transparent backgrounds or partial alpha therefore match a freshly written golden with zero mismatches.

### Updating goldens

Pass `-update-golden` or set `UPDATE_GOLDEN=1` (`true` / `yes`) to write or overwrite golden PNGs instead of failing on differences:

```sh
go tool nsgo test ./pkg/gametest -update-golden
UPDATE_GOLDEN=1 go tool nsgo test ./pkg/gametest
```

## Where failure images go

When `AssertGolden` or `AssertGoldenAt` detects mismatched pixels, it writes two PNGs that outlive the test for inspection—the actual frame (`<name>.got.png`) and the visual diff (`<name>.diff.png`, unchanged pixels dimmed in grayscale and differing pixels highlighted in solid magenta `#ff00ff`)—and prints both paths in the failure message:

- **Default**: next to the golden file, at `<dir>/<name>.got.png` and `<dir>/<name>.diff.png` (for `AssertGolden(t, "scene", img)`, `testdata/golden/scene.got.png` and `testdata/golden/scene.diff.png`). Both patterns (`*.got.png` and `*.diff.png`) are ignored by Git.
- **Custom or CI directory**: set `GOLDEN_DIFF_DIR` to write failure images under that directory instead, so CI can upload one artifact folder. When the golden path lies under `testdata/golden/`, its relative subdirectory is preserved beneath `GOLDEN_DIFF_DIR` to avoid name collisions.

On a later passing or `-update-golden` run, `AssertGoldenAt` removes any stale `<name>.got.png` and `<name>.diff.png` at those paths.

## Comparing image draws

When a test checks where sprites land rather than exact pixels, `ImageDraws(ops)` replays transforms, alpha, composite modes and clips to return each drawn image rectangle regardless of whether it was recorded as individual `DrawImageFrom` ops or packed into a `DrawAtlas`. `AssertSameImages(t, got, want)` asserts that two op recordings produce the same sequence of image draws within floating-point tolerance (`1e-3`).

## Photosensitivity analysis

`AnalyzePhotosensitivity` checks a rendered frame sequence for more than three flashes in any one second and for high-contrast stripe patterns covering at least 20 percent of the frame. A flash is a pair of opposing changes of at least 0.1 in the frame's mean relative luminance (sRGB decoded to linear light) where the darker state is below 0.8; a fade that keeps going one way counts as one change. A 3 Hz strobe passes and a 5 Hz one fails. Set `PhotosensitivityOptions.FrameRate` when the sequence was captured at a rate other than the default 60 Hz, such as `PhotosensitivityOptions{FrameRate: 30}`. The report lists the first failing second as a `flash` failure and every striped frame as a `pattern` failure, each with its frame range. Saturated red flashes are not checked yet.
