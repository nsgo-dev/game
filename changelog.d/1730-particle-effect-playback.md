### Added

- `game/particles`: effect files play through `EffectPlayer`, which builds one emitter per effect emitter, loads file-backed 2D and 3D emitters, honours each emitter's `delay`, `duration` and `minQuality` against `quality.Level`, reports death and collision events through `OnEvent` with per-emitter opt-in and rate limits, culls by distance and camera view, and binds any numeric or color config field to a parameter with an optional scale (#1730).
- `game/sceneformat`: an object's `particles` block can name an `effect` file and set its declared `params`, building an `EffectPlayer` that `BuiltScene` starts, steps, syncs and draws; `BuiltScene.SetParticleQuality` passes the game's quality level to it (#1730).
- `game/tooling/assetcheck`: `game check` validates effect files, their file-backed emitters, an atlas's frames and the parameters a scene sets (#1730).
