# Agent Note: Stateful built-in bus effects, sidechain routing and lookahead limiting

Status: implemented

## Problem

Earlier work under #1399 ([sound-effects-1399](2026-11-29-sound-effects-1399.md), [sound-more-effects-1399](../feature/2026-11-30-sound-more-effects-1399.md)) added the full built-in bus effect constructors and YAML unions, and [software-mixer-1398](2026-11-29-software-mixer-1398.md) added `StatefulBusEffect` and `SoftwareMixer`. However, none of the built-in effects implemented `StatefulBusEffect`, so `SoftwareMixer.SetBusEffects` silently skipped every built-in effect. Three remaining requirements from #1399 were also open: sidechain compressor routing (`compressor.sidechain` with missing-bus and cycle rejection), a true-peak-safe lookahead limiter with configurable `releaseMs`, and low-shelf/high-shelf band support inside `EQ`.

## Decision

Every built-in bus effect in `pkg/sound` implements `StatefulBusEffect` in `pkg/sound/dsp_stateful.go`. Each `Instance(sampleRate, channels)` pre-allocates its filter memory, ring buffers, monotonic lookahead deque, envelope trackers, and grain buffers with bounded upper limits, so `EffectInstance.Process(block []float32)` runs with zero heap allocations per audio block and flushes denormals on feedback and IIR state.

Because `pkg/sound` is a Stable package, all API additions are strictly additive:

- `SidechainCompressor(thresholdDB, ratio, attackMs, releaseMs, sidechain)` constructs a compressor keyed by another bus. `SidechainEffectInstance` is an optional interface embedding `EffectInstance` (`SidechainBus() string` and `ProcessSidechain(block, key []float32)`), avoiding any breaking change to `EffectInstance`.
- `SoftwareMixer` records each processed bus's latest block into a reused tap buffer (`taps[bus]`). `Mix` passes the sidechain bus's tap to `SidechainEffectInstance`, and `MixBuses(dst, inputs)` evaluates buses in deterministic topological sidechain order (key buses before keyed buses, alphabetical tie-breaking, including key buses that declare no effects of their own) while clearing taps for absent buses so keyed compressors release smoothly. `ResetSidechain` clears taps between manual `Mix` sequences.
- `LookaheadLimiter(ceilingDB, releaseMs)` preserves `Limiter(ceilingDB)`'s documented sample-clipping contract while adding a 5ms lookahead brickwall limiter with 4x polyphase Lanczos-4 true-peak detection, an O(1) sliding-window maximum peak deque, smooth attack across the lookahead window, exponential release over `releaseMs`, and a final safety clamp to `[-ceiling, +ceiling]`. Offline `ProcessSamples` compensates the lookahead latency so WAV output stays phase-aligned.
- `EQBand` gains an optional comparable `Kind EQBandKind` field (`EQBandPeaking` zero-value default, `EQBandLowShelf`, `EQBandHighShelf`), keeping existing keyed literals and behavior intact.
- `PitchShift.Instance` uses a dual complementary Hann-windowed rotating-tap circular delay line (`w(p) + w(p+0.5) == 1`) so streaming blocks keep exact 1:1 duration with continuous phase and zero allocations.

Both `pkg/resource/buses.go` and `pkg/project/project.go` add the same optional YAML fields (`compressor.sidechain`, `limiter.releaseMs`, `eq.bands[].kind`), enforce missing-bus and DFS cycle rejection for `compressor.sidechain` with `*loaderr.Error` field paths, and expose `BusLayout.ApplySoftware` and `project.File.ConfigureSoftwareMixer`. `website/public/schemas/game.v1.json` is regenerated to match, and `pkg/editor/audio_mixer_panel.go` clamps and edits `limiter.releaseMs`.

## Alternatives considered

### Replace `Limiter(ceilingDB)` in place with lookahead limiting

Changing `Limiter(ceilingDB)` to introduce a lookahead window and envelope release would violate `pkg/sound`'s Stable API contract and break callers and tests (`TestLimiterNeverExceedsItsCeiling`) that rely on exact pass-through of samples below the ceiling on short buffers. Adding `LookaheadLimiter(ceilingDB, releaseMs)` and mapping YAML `limiter.releaseMs > 0` to it preserves backward compatibility while delivering true-peak lookahead limiting whenever release time is configured.

### Add a `ProcessSidechain` method directly to `EffectInstance`

Adding a method to an exported interface in a Stable package is a breaking API change. Defining `SidechainEffectInstance` as a separate optional interface embedding `EffectInstance` lets `SoftwareMixer` detect sidechain-capable effects without breaking existing external `EffectInstance` implementations.

### Share one Go struct type between `pkg/resource` and `pkg/project`

`pkg/project.Effect` uses `time.Duration` for `delay.time` and carries `schema:` reflection tags plus `flow` YAML formatting tailored to `game.yaml`, whereas `pkg/resource.BusEffect` uses float `delay.seconds` and block YAML style. Keeping the two struct definitions synchronized by contract and tests avoids a breaking YAML format change to either `game.yaml` or `*.busLayout.yaml` while matching all new effect field names and validation ranges identically.

## Consequences

- Every built-in bus effect now runs continuously across audio blocks in `SoftwareMixer` with zero per-block heap allocations, bounded memory, and numerical stability verified against extreme/non-finite parameters.
- Sidechain ducking (such as ducking `music` under `dialogue`) works end-to-end from `game.yaml` or `busLayout` YAML through `SoftwareMixer.MixBuses`, while invalid sidechain references and cycles fail deterministically at load time.
- Streaming `LookaheadLimiter` introduces a fixed 5ms lookahead delay on its bus (while offline `ProcessSamples`/`ProcessWAV` compensates latency to zero).
- Live real-time native `sound.Mixer` voice-graph DSP routing (beyond load-time WAV processing and opt-in `SoftwareMixer`) remains separate from this change.
