# Agent Note: Adaptive music resource format and runtime engine

Status: implemented

## Problem

Music playback only supported one streaming track at a time with frame-timed crossfades (`sound.Music`) or a two-file intro/loop handoff (`PlaySections`), leaving no way to switch clips on beat/bar boundaries, play a transition stinger once before entering a new state, keep layered stems in sample-exact lockstep with smooth per-stem fades, or run deterministic seeded playlists. Furthermore, `pkg/sound` is Stable while `pkg/resource` (which already imports `pkg/sound`) and `pkg/rhythm` are Experimental, so connecting `*.music.yaml` files and `rhythm.Timing` to `sound.Mixer` must not introduce an import cycle or make a Stable package depend on Experimental ones.

## Decision

1. **Versioned YAML resource (`pkg/resource/music.go`)**: `type: music`, `version: 1` defines `bpm`, `beatsPerBar`, named `clips` (each with either a single `source` or synchronized `stems`, optional `loop` and `next`), `transitions` (`from` clip name or `"*"`, `to`, `at: immediate | beat | bar | clipEnd`, `fadeOut`, `fadeIn`, optional `via` stinger), and optional `playlist` (`order: linear | sequential | shuffle`, `crossfade`, `seed`). All source and stem paths are validated as project-relative paths via `fs.ValidPath`, unknown fields are refused (`KnownFields(true)`), and `Encode` emits deterministic 2-space YAML. `Library.Music(path)` shares one `*resource.Music` per path.
2. **Stability-safe bridge (`sound.MusicPieceSource` and `sound.BeatTiming`)**:
   - `pkg/sound` defines `MusicPiece` (with `MusicClip`, `MusicTransition`, `MusicPlaylist`), `MusicPieceSource` (`MusicPiece() MusicPiece`), and `BeatTiming` (`Time`, `Beat`, `Bar`, `BeatsPerBar`).
   - `*resource.Music` implements `sound.MusicPieceSource` via `Music.MusicPiece()`, and `*rhythm.Timing` satisfies `sound.BeatTiming` directly with zero adapter boilerplate. Callers pass `*resource.Music` straight into `mixer.Interactive("music", piece)` and an optional `*rhythm.Timing` into `InteractiveOptions.Timing` / `SetTiming`, while `pkg/sound` stays Stable with zero Experimental imports and no import cycle.
3. **Audio-clock scheduling and graceful fallback (`pkg/sound/interactive.go`)**:
   - Where `audio.CanSchedule(cx)` is true and clip sources fit within `audio.SoundLimits`, `InteractiveMusic` preloads clip sources with `audio.LoadSound` and issues `Sound.Play(audio.Voice{StartAt, Loop, Volume, Muted})` on `audio.Now(cx)`. Bar/beat switches pre-schedule the target clip (or `via` stinger at `switchTime` followed by the destination clip at `switchTime + stingerDuration`) on the exact beat/bar boundary, and every stem of a clip receives the identical `StartAt` timestamp.
   - Where `audio.CanSchedule(cx)` is false or `audio.LoadSound` returns `audio.QuotaExceeded` (long streaming tracks exceeding `SoundLimits.MaxDuration`), playback falls back seamlessly to `audio.Player` on the nearest engine turn, participating in `Blocked()` / `Mixer.Unblock()` autoplay recovery.
   - `SetStemVolume` and `FadeStemVolume` persist per-clip stem mix levels before, during, and across transitions; `Mixer.apply()`, pause/resume, suspend, backgrounding, bus effects, bus ducking, and `DebugSnapshot` include active `InteractiveMusic` instances alongside `Music`. Pausing the mixer freezes the beat clock, pending transitions and handoffs of a clip played through `audio.Player`, which pauses at its position. A clip scheduled as `*audio.Sound` playbacks cannot pause (`audio.Playback` has no pause or seek and `audio.Voice` no start offset), so it plays on in silence like an effect and its clock, transitions and handoffs keep running in step with the audio; freezing the clock there would leave bar sync lagging the audio by the pause length and leave silence after clips that ended during the pause. `OnBeat`/`OnBar` callbacks are withheld while the group is silenced. Switching back to the current clip while a switch is pending restores the clip's own continuation (playlist advance, `next`, or a stinger's destination) that queuing the switch dropped.
   - `PlayPlaylist` / `SetPlaylistSeed` shuffle with a seeded `math/rand/v2` PCG stream and avoid immediate repeats across cycle boundaries.
4. **Asset tooling (`pkg/tooling/refs`, `pkg/tooling/assetcheck`)**: `refs.Scan` tracks every `clips[*].source` (`FieldMusicSource`) and `clips[*].stems[*]` (`FieldMusicStem`) in `type: music` resources so `game mv` and `game index` rewrite audio paths in place and `game check` validates both `*.music.yaml` schemas (`assetcheck.Report.Music`) and audio file existence with moved-file hints.

## Alternatives considered

### Importing `pkg/resource` and `pkg/rhythm` directly from `pkg/sound`

Strongest argument: `Mixer.Interactive` could accept `*resource.Music` and construct `*rhythm.Timing` directly without defining mirror types or interfaces in `pkg/sound`.

Rejected because `pkg/resource` already imports `pkg/sound` (causing an immediate Go import cycle), and `pkg/sound` is Stable while both `pkg/resource` and `pkg/rhythm` are Experimental (`TestStabilityTable` forbids Stable packages from importing Experimental ones). Defining `MusicPieceSource` and `BeatTiming` in `pkg/sound` lets `*resource.Music` and `*rhythm.Timing` plug in directly while also keeping `pkg/sound` usable standalone without YAML resources.

### Playing all adaptive music strictly through `audio.Player`

Strongest argument: `audio.Player` streams arbitrarily long tracks without hitting `audio.SoundLimits.MaxDuration` (5 s default).

Rejected because NSGo's `audio.Player` has no `StartAt` scheduling API; coordinating multiple stems or bar-synced stingers strictly through `audio.Player` would always align to display frames rather than the audio clock. Using `audio.Sound` + `Voice.StartAt` whenever `audio.CanSchedule` is true and sources fit `SoundLimits` (with automatic `audio.Player` fallback on `!CanSchedule` or `audio.QuotaExceeded`) gives sample-exact scheduling and stem lockstep while never breaking long streaming tracks.

### Encoding adaptive music state machines solely in Go code

Strongest argument: avoids maintaining a YAML schema and validator.

Rejected because it prevents `game check`, `game mv`, `game index`, and editor tooling from inspecting clips, stems, and transitions or tracking moved audio assets.

### Freezing the beat clock of scheduled clips while paused

Strongest argument: `Mixer.SetPaused` documents that music resumes from where it paused, and freezing the clock matches that for `audio.Player` clips.

Rejected because a scheduled `audio.Playback` cannot pause: it keeps advancing in silence. A frozen clock would lag the audio by the pause length, so bar-synced switches and `OnBeat`/`OnBar` would land off the downbeat after resume, and a non-looping clip, stinger or playlist track that ended during the pause would leave silence until the frozen timer ran out. Stopping the voices and relaunching them at the paused position needs a start offset that `audio.Voice` lacks, and falling back to `audio.Player` would give up sample-exact scheduling. Scheduled clips therefore keep their clock running and play on in silence, as effects do.

## Consequences

- **Benefits**: Games get sample-exact bar/beat/clipEnd/immediate transitions, single-shot `via` stingers, lockstep layered stems with smooth fades, deterministic seeded playlists, `OnBeat`/`OnBar` callbacks, full `Mixer` pause/ducking/unblock integration, `game check` / `game mv` asset safety, and a runnable exploration/combat example (`examples/adaptivemusic`), with zero impact on `pkg/sound`'s stability tier or `examples/caverun` binary size.
- **Costs**: `pkg/sound` carries its own runtime mirror types (`MusicPiece`, `MusicClip`, `MusicTransition`, `MusicPlaylist`) alongside `pkg/resource.Music`, and games wanting sample-exact `StartAt` scheduling for tracks longer than 5 seconds must raise `audio.SetSoundLimits` (otherwise those clips fall back automatically to `audio.Player`).
