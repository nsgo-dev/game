# Agent Note: Direct UASTC/ETC1S KTX2 transcoding and stepped loading

Status: implemented

## Problem

`ktx2.Texture.Transcode` decoded every Basis Universal (UASTC and BasisLZ/ETC1S) mip level to RGBA8 and re-encoded it with general-purpose encoders, taking ~220–690 ms natively and ~450–900 ms on `js/wasm` per 1024×1024 level (and degrading UASTC→BC7 quality by forcing BC7 Mode 6). Because Go on `js/wasm` runs all goroutines on one browser thread without preemption, loading universal textures froze the page and its loading bar.

## Decision

1. **Direct block-to-block transcoders in `pkg/ktx2`**:
   - `parseUASTCBlock` unpacks 16-byte UASTC blocks via zero-loop 128-bit integer shifts (`bits128`), and `decodeUASTCBlock` delegates to it as well.
   - **UASTC → ASTC 4x4**: lossless 1-to-1 conversion across all 19 UASTC modes using verified ASTC 4x4 partition seeds (`uastcPat24916ToASTC`, `uastcPat7ToASTC`, `uastcPat3ToASTC`), BISE trit/quint encoding (`astcEncodeISE128`), blue-contraction prevention on CEM 8/12 (swapping endpoints and inverting weights when `sum(RGB0) > sum(RGB1)`), and 2-instruction 128-bit bit reversal for ASTC weight order.
   - **UASTC → BC7**: table-driven multi-mode conversion across all 19 UASTC modes into BC7 modes 1, 2, 3, 5, 6, and 7 (with Mode 5 exact 0-error solid blocks for UASTC Mode 8, Mode 2 3-subset mapping for UASTC Mode 7, Mode 5 rotation for dual-plane modes 6/11/13/17, and exact alpha=255 preservation on opaque Mode 6 blocks).
   - **UASTC → BC1/BC3/ETC2/ETC2RGBA**: direct endpoint/weight remapping for single-subset blocks and pure-integer fast paths (farthest-pair + 2-means for BC1, integer Planar + luma-span ETC1 + high-error T/H fallback for ETC2, span-LUT binary search for EAC alpha). Notice `pkg/ktx2`'s own UASTC encoder leaves transcoding hint bits zeroed, so transcoders do not rely on UASTC hint bits and work identically on both `pkg/ktx2`-encoded and `basisu`-encoded files.
   - **ETC1S → ETC2/ETC2RGBA/BC1/BC3/BC7/ASTC4x4**: lossless bit-exact differential ETC1 conversion for ETC2 RGB, precomputed `[32][8]` optimal EAC lookup for alpha slices, and tight `[minSel..maxSel]` per-selector range mapping for BC1, BC3, BC7 (Mode 6 opaque / Mode 5 dual-plane alpha), and ASTC 4x4 (CEM 8 4-bit opaque / CEM 12 dual-plane alpha).
   - `Texture.Transcode` and `Texture.TranscodeLevel` dispatch to the direct transcoders when source and target allow, and fall back to decode-and-encode otherwise.
2. **Incremental time-budgeted stepping across `pkg/ktx2`, `pkg/render3d`, and `pkg/assets`**:
   - `ktx2.Texture.NewTranscoder(target)` returns a `*ktx2.Transcoder` with `Step(budget time.Duration) bool` (advancing in 256-block chunks), `Progress() float64`, `Levels() ([]Level, error)`, `Err() error`, and `Result() (any, error)`.
   - `render3d.StartLoadKTX2` returns a `*render3d.KTX2Loader` wrapping `*ktx2.Transcoder` and GPU mip upload, with `Step`, `Progress`, `Texture`, `Result` (returning `*KTX2Asset`), and `Close`.
   - `pkg/assets` defines structural `Stepper` (`Step(time.Duration) bool`, `Result() (any, error)`) and `SteppedLoader`, plus `WithStepBudget` (default `DefaultStepBudget = 4ms`) and `Group.AddStepped`. `Group` drives each step on the engine goroutine and yields with a 1 ms timer between steps so `js/wasm` returns to the browser event loop and paints loading progress smoothly, without `pkg/assets` importing `pkg/ktx2` or `pkg/render3d`.
3. **CI benchmark gate**: `BenchmarkTranscodeUASTC` checks per-target 1024×1024 budgets on both native and `js/wasm`, and `.github/workflows/quality.yml` runs both native and Node `js/wasm` invocations in the `benchmarks` job.

Related notes: [KTX2 compressed GPU textures](2026-11-24-ktx2-compressed-gpu-textures.md), [BasisLZ/ETC1S KTX2 decoder and ASTC decoder](2026-11-25-ktx2-etc1s-and-astc-decoder.md), and [Incremental KTX2 transcoding](2026-11-29-ktx2-transcode-level.md).

## Alternatives considered

- **Using UASTC transcoding hint bits for ETC2/BC1**: `basisu` populates hint bits (`ETCI0`, `ETCI1`, `ETC2T`, `ETC2M`, `BC1H0/1`), which would make `basisu`-only files slightly faster to ETC2/BC1. However, `pkg/ktx2.Encode(..., FormatUASTC)` zeroes hint bits, so trusting hints would corrupt quality on textures written by `game tex` / `game assets` and `BenchmarkTranscodeUASTC`. Computing endpoints/weights directly from the decoded UASTC block works uniformly for both encoders.
- **Importing `pkg/render3d` or `pkg/ktx2` directly in `pkg/assets`**: would add `Group.AddKTX2` convenience, but would pull `nsgo/gpu` and all KTX2 codecs into every 2D game and violate `benchmarks/web-budget.json` and `benchmarks/caverun-web-budget.json`. Defining a structural `assets.Stepper` interface keeps `pkg/assets` dependency-free while accepting `render3d.StartLoadKTX2` and `ktx2.Texture.NewTranscoder` directly.
- **Scheduling stepped work via `core.Scope.RequestAnimationFrame`**: yields cleanly to browser frames, but `RequestAnimationFrame` waits forever on headless hosts without display frames. Using a 1 ms timer yield between engine-goroutine `Post` steps yields to browser paint on `js/wasm` while also completing promptly on headless tests and non-graphical hosts.

## Consequences

- **Benefits**: 1024×1024 UASTC transcoding drops from ~221 ms / ~453 ms (BC7 native / wasm) and ~81 ms / ~251 ms (ASTC native / wasm) to ~3.6 ms / ~12.2 ms (BC7) and ~3.6 ms / ~10.0 ms (ASTC) — 17–61× faster natively and 25–39× faster on `js/wasm`. UASTC→ASTC 4x4 and ETC1S→ETC2 RGB are pixel-exact lossless, and UASTC→BC7 preserves multi-subset and dual-plane UASTC fidelity. Single-threaded `js/wasm` apps can spread loading across frames via `Group.AddStepped` + `StartLoadKTX2` with smooth reactive progress.
- **Costs**: Adds ~1,100 lines of pure-Go transcode tables and packers in `pkg/ktx2` (with small lookup tables built in `init()`), and adds a Node `js/wasm` benchmark step to `quality.yml`. `pkg/assets` callers pass a small closure wrapping `render3d.StartLoadKTX2` rather than a dedicated `Group.AddKTX2` method.
