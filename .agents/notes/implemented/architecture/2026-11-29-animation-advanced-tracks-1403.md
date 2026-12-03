# Agent Note: Advanced animation tracks, Bezier keys, playback speed and queue

Status: implemented

## Problem

Animation clips could only key numeric values (linear/step/smooth/named eases) and discrete sprite frames, events delivered bare strings with no arguments, clips could not trigger sounds or nested clips at runtime, scene objects and components had no keyable color tint, and `animclip.Player` lacked playback speed, reverse playback, and clip queueing (#1403).

## Decision

Extend `resource.Animation` (keeping `version: 1` with all new fields optional so legacy clips round-trip byte-for-byte), `sceneformat`, `animclip`, tooling, and the editor animation timeline as one coherent contract:

- **Color tracks & tint**:
  - `resource.Track` accepts `Colors []ColorKey` (mutually exclusive with `Keys` and `Frames`), evaluated by `Track.EvalColor`, `Animation.SampleColors`, and channel-clamping `resource.LerpColor`.
  - `sceneformat.ObjectDoc` and `ObjectOverride` gain optional CSS string `Tint` (applied in `Build` and `BuiltObject.Sync` onto `Sprite.Tint`), and `sceneformat.FieldKind` gains `FieldColor`.
  - `animclip` adds `PropertyTint` (`"tint"`) and `KindColor`, packing 32-bit `core.Color` losslessly into the existing `Binder` `float64` signature (`ColorValue`, `Property.Color`, `FormatColor`) without breaking existing `Binder` implementations.
- **Cubic Bezier keys**:
  - `resource.InterpBezier` (`"bezier"`) and optional `In`/`Out` `*[2]float32` (`[dt, dv]`) control-point offsets on `resource.Key` keep `Key` comparable and omit cleanly when nil.
  - Validation refuses non-finite handles, `out[0] < 0`, `in[0] > 0`, and handles reaching past neighboring keys so time $X(s)$ stays monotonically non-decreasing on $[0, 1]$. `resource.EvalBezierSegment` solves $X(s) = u$ via bracketed Newton-Raphson with bisection fallback for degenerate zero-slope tangents and clamps non-finite/out-of-range unvalidated inputs.
- **Event arguments, sound keys, and nested clip keys**:
  - `resource.Event.Args` validates finite scalar values only (`string`, `bool`, integers, finite floats). `animclip.Player.OnEventArgs` (`SetOnEventArgs`) delivers a shallow clone per firing so callbacks cannot mutate stored args across loops.
  - `Player.WithMixer` (with `WithSoundFS`, `WithSoundResolver`, `WithAudioSource`, and `OnSound`) plays `resource.Sound` variants (or raw sources) through `sound.Mixer` during `Update` and never during `Seek`.
  - `Player.WithClips` spawns sub-players scoped to `ClipKey.Target` via a target-remapping binder, aligning mid-step trigger overshoot so nested clip timing is step-size independent. `CheckClips` / `CheckClipsProps` and `tooling/assetcheck` refuse nested clip cycles and depth > `MaxNestedClipDepth` (16), and `Player` enforces the same ancestor/depth guard at runtime. `tooling/refs` tracks `sounds[].sound` (`FieldSound`) and `clips[].clip` (`FieldClip`) across moves.
  - A nested clip keeps playing after its parent clip ends: `Update` keeps advancing sub-players once the parent timeline is done, and `Done` waits for every nested clip that does not loop. Each nested key keeps at most one sub-player; when the key fires again (every pass of a looping parent) it replaces the one it started before. A looping nested clip plays until that replacement, a `Seek`, a `Restart` or a queue advance, and does not hold back `Done`, so a looping parent with a looping nested key holds one sub-player, not one per pass.
  - Sound keys load each variant once per player and play the cue's pitch as `audio.Voice.Rate`, as `sound.Cue`'s own plays do; a trigger that lands while that variant still loads queues its voice for the load instead of starting a second one. `Player.Close` closes the loaded effects (`sound.Effect.Close`) and the nested sub-players, and the editor closes its preview player each time it rebuilds it. Sub-players share their root's cache and leave closing it to the root.
- **Playback speed, reverse playback, and queue**:
  - `Player.SetSpeed` ignores `NaN`/infinite values, freezes at `0`, and flips `tween.Timeline.Reverse(speed < 0)` so negative speeds play backwards and cross events in exact reverse order with overflow-safe duration scaling.
  - `Player.Queue(clip)` validates and binds clips up front and plays them FIFO as non-looping clips finish, carrying leftover step time seamlessly across clip boundaries.
- **Editor timeline**:
  - `pkg/editor` renders color track swatches (`anim-key-color`), event args (`anim-event-args`), sound lane (`anim-sound-*`), and nested clip lane (`anim-nested-clip-*`), with undoable commands and live sound preview during `PlayClip`/`StepClip` (never on `SeekClip`).

## Alternatives considered

- **Changing `animclip.Binder` or `NewPlayer` signatures (e.g. adding variadic options or a multi-type value union)**: Strongest argument is direct typed color setters and constructor-time option injection. Rejected because changing `NewPlayer` or `Binder` would break every existing caller and trigger experimental `apidiff` breaks; fluent `WithMixer`/`WithClips` methods and lossless 32-bit `core.Color` packing inside `float64` (53-bit exact integer mantissa) preserve full API compatibility.
- **Encoding sounds and nested clips as event-name conventions**: Strongest argument is zero schema additions. Rejected because `tooling/refs`, `tooling/assetcheck`, and the editor timeline could not distinguish, rewrite, cycle-check, or preview sound and clip lanes.
- **Bumping animation schema version to 2**: Rejected because all added fields are optional and legacy `version: 1` clips load and round-trip byte-for-byte unchanged.

- **Refusing `loop: true` on nested clips in `CheckClips` and `assetcheck`**: Strongest argument is that it removes the unbounded growth without new runtime rules. Rejected because a looping effect on a child object (a sparkle under an idle loop) is a reasonable thing to author; replacing per key bounds the sub-players at the number of nested keys while keeping it.
- **Resampling the variant's PCM to each picked pitch**: Strongest argument is that the pitch range is not held to the 0.5 to 2 rate range a voice takes. Rejected because every trigger with a pitch other than 1 decoded, resampled and loaded a new sound that nothing closed, so a looping footstep clip grew memory without bound; the rate range covers the pitch ranges sound resources use, and `sound.Cue` already plays pitch this way.

## Consequences

- **Benefits**: Single-clip authoring for hit flashes, custom Bezier arcs, parameterized gameplay cues, timed sound effects, and sub-object nested animations with deterministic runtime playback, static cycle/reference checking, and full editor timeline visibility.
- **Costs**: `Player.Queue` compiles and binds queued clips eagerly on `Queue` (small upfront allocation per queued clip in exchange for fail-fast validation); `EvalBezierSegment` solves a 1D cubic per sample on Bezier segments (bounded by <= 12 Newton + <= 52 bisection iterations in the worst degenerate case).
