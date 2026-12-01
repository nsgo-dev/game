# Agent Note: Deterministic movie frame capture (`movie.yaml`)

Status: implemented

## Problem

A running `game.Loop` could step deterministically and capture individual frames,
but nothing drove fixed-rate frame capture to disk across slow renders without
dropping frames, recorded a reproducible manifest (`movie.yaml`), or wired the
same recorder into `game dev`, the runtime MCP bridge, and the editor Play bar.

## Decision

`gamedebug.RecordMovie(cx, loop, opts)` (a thin wrapper over `StartMovie`, which
returns `*MovieSession`) pauses `loop`'s real-time clock, advances exactly
`loop.StepRate() / opts.FPS` fixed updates per output frame (refusing rates that
do not divide cleanly), captures each frame via `opts.Capture` or `cx.Capture`,
writes `frame-000001.png` through `os.Root`, and only starts the next frame
after the previous write completes. When `opts.Audio` is provided (for example
pulling offline from `sound.SoftwareMixer`), exact cumulative frame sample
counts are encoded as 16-bit PCM `audio.wav` via `sound.EncodeWAV`; otherwise
the session writes video only and records `audio: video-only`. Finishing or
stopping writes canonical `movie.yaml`, closes the `os.Root`, and restores
`loop.Paused`.

### `movie.yaml` schema (version 1)

`MovieManifest` is plain YAML with fixed field order, no timestamps or random
IDs, `KnownFields(true)` parsing, trailing-document rejection, and a lossless
`ParseMovieManifest` / `EncodeMovieManifest` round trip:

- `version`: `1`
- `fps`, `rate`: positive integers with `rate % fps == 0`
- `frames`, `steps`: non-negative integers with `steps == frames * (rate / fps)`
- `size`: `{width, height}` in pixels (positive when `frames > 0`)
- `seed`: deterministic RNG seed (`uint64`)
- `replay`: optional slash-separated `.replay.yaml` path
- `audio`: `"video-only"` or `"audio.wav"` (when `"audio.wav"`, `audioSampleRate` and `audioChannels` must be positive; when `"video-only"`, both must be 0)

### Concurrency and deadlock boundary on live `core.Scope`

When `cx != nil`, `Loop.StepNow`, `BeforeCapture`, and `cx.Capture` execute on
the engine goroutine while `opts.Capture`, PNG encoding, and `os.Root.WriteFile`
run off-thread so slow renders never freeze the UI or drop frames. `Stop()` may
be called from the engine goroutine itself (Play bar Stop button or MCP tool
handler), so `Stop()` never blocks waiting for a queued `cx.Post` or in-flight
`cx.Capture` callback; it only waits for an active off-thread write (which never
blocks synchronously on the engine goroutine), cancels `ctx`, flushes
`movie.yaml` and optional `audio.wav`, and lets any abandoned `cx.Capture`
callback exit on seeing `stopping`.

### CLI, MCP, and editor wiring

- `game dev` adds `-movie`, `-movie-fps`, `-frames`, and `-replay`, passing
  `NSGO_GAME_MOVIE_DIR`, `NSGO_GAME_MOVIE_FPS`, `NSGO_GAME_MOVIE_FRAMES`, and
  `NSGO_GAME_MOVIE_REPLAY` for `gamedebug.DevMovieOptions`. When `-movie` is
  present, leading `-fps <int>` is normalized to `-movie-fps=<int>` so both the
  documented `game dev -movie out/ -fps 60` form and the existing boolean
  `game dev -fps` performance-monitor flag continue to work without conflict.
- `pkg/mcp` registers `game_movie_start` and `game_movie_stop`, confining output
  subdirectories inside `Config.MovieDir` (or `Config.ScreenshotDir`) through
  `os.Root` and reusing `gamedebug.StartMovie` with `CaptureFrame`, software
  rasterization (`BeforeCapture` + `RenderRGBA`), or `cx.Capture`.
- `pkg/editor` adds the Play bar **Movie** action (both local Play mode via
  `gamedebug.StartMovie` and Remote Play bar via `game_movie_start` /
  `game_movie_stop`), flushing `movie.yaml` if Play mode is stopped while
  recording.

## Alternatives considered

- **Encoding MP4 in-process**: rejected to keep the repository free of C/FFmpeg
  encoder bindings; external `ffmpeg` consumes `frame-%06d.png` (and optional
  `audio.wav`) directly.
- **Replacing `game dev -fps` bool with an int flag**: rejected because existing
  `game dev -fps ./mygame` invocations rely on bare `-fps` toggling NSGo's
  performance monitor. Adding `-movie-fps` with numeric `-fps <int>` aliasing
  under `-movie` preserves compatibility while matching the CLI ergonomics.
- **Blocking `Stop()` on `cx.Post` finalization**: rejected because calling
  `Stop()` from the engine goroutine (editor Play bar click or MCP handler)
  would deadlock the engine thread.

## Consequences

- Benefits: Deterministic, byte-identical PNG sequences and optional offline
  `audio.wav` across runs and machines even when capture is slower than real
  time; single recorder implementation shared across Go API, CLI env wiring,
  MCP tools, and editor Play bars; release builds (`-tags release`) compile out
  all recording code and return an explicit unavailable error.
- Costs: Games using host-driven `sound.Mixer` rather than a pull-mode
  `MovieOptions.Audio` callback capture video only (`audio: video-only`) until
  full pull-mode voice mixing is wired; `BeforeCapture` / `Capture` callers that
  rely on `RenderRGBA` inherit the software rasterizer's partial-render limits
  unless `CaptureFrame` or `cx.Capture` is used.
