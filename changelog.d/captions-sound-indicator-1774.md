### Added

- `game/pkg/resource`: `resource.Sound` (`*.sound.yaml`) supports an optional `caption` block (`key`, `kind: sfx | important | music | chatter`, `minInterval`) with strict validation and conversion to `sound.Caption` (#1774).
- `game/pkg/sound`: `Caption`, `CaptionKind`, `CaptionEvent`, `Effect.Caption`, `CueOptions.Caption`, `Cue.Caption`/`SetCaption`, `PlayOptions.Caption`, `Spatial3D.Front`, and `Mixer.SetCaptionHandler` report pre-mono stereo pan, 3D front/behind projection, screen-space bearing angle, and audible loudness whenever captioned sounds play (#1774).
- `game/pkg/a11y`: `BindSoundCaptions`, `CaptionEmitter.EmitSound`, 3D front (`[^]`) and behind (`[v]`) directional formatting, `DialogueCaptionBridge` for `dialogue.Runner`, and `SoundIndicatorView` / `DrawSoundIndicators` drawing loudness-scaled directional edge arcs that respect `ReduceMotion` and `HighContrast` (#1774).
- `game/pkg/vn`: `CaptionBridge` (`NewCaptionBridge`) mirrors `Presenter` dialogue lines (with stripped rich-text markup and cast display names, optionally voiced-only) into an `a11y.CaptionTrack` (#1774).
- `examples/caverun`: wired captioned positional effects through `a11y.BindSoundCaptions`, `a11y.CaptionsView`, and `a11y.SoundIndicatorView` (#1774).
