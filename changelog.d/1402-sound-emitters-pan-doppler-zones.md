### Added

- `game/sound`: live 2D playback handles (`Effect.Play2D`, `Cue.Play2D`, `Playback2D`, `Mixer.SetListener2D`), opt-in 2D/3D Doppler pitch shifting (`Listener3D.Velocity`, `Listener2D.Velocity`, `Playback3D.SetVelocity`, `Playback2D.SetVelocity`, `DopplerFactor3D`, `DopplerFactor2D`), distance low-pass filtering (`DistanceCutoffHz`, `SoftwareVoice`, `SoftwareMixer.MixVoice`), auxiliary bus sends (`SoftwareMixer.SetBusSend`), and spatial sound zones (`Zone`, `RectZone`, `CircleZone`, `BoxZone`, `SphereZone`, `ZoneRouter`, `Mixer.SetZones`, `StepZones2D`, `StepZones3D`) (#1402).
- `game/resource`: `doppler` and `spatial.farCutoffHz` fields on `resource.Sound` (`*.sound.yaml`) (#1402).
- `game/sceneformat`, `game/scene3d`: built-in `sound` component (`RegisterSoundComponent`, `SoundComponentRegistry`), 2D/3D scene sound emitters with automatic `far` distance voice culling and re-entry restart (`BuiltScene.SoundEmitters`, `BuiltScene.UpdateSounds`, `BuildSoundEmitters3D`, `SoundScene3D`, `scene3d.AttachmentSoundEmitter`), and scene sound zone extraction (`BuiltScene.SoundZones`, `ExtractSoundZones2D`, `ExtractSoundZones3D`) (#1402).
- `game/tooling/assetcheck`, `game/tooling/refs`: scene sound emitter path and `.sound.yaml` validation with exact file/line diagnostics and `refs.PlanMove` path rewriting (#1402).

### Changed

- `game/sound`: `Playback3D.refresh` and `Mixer.SetListener3D` now update stereo pan live on `audio.Playback.SetPan` as sources or listeners move (#1402).
