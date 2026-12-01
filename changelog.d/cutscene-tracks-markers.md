### Added

- `game/cutscene`: add `signal` marker tracks (`TimelineTarget.OnSignal`, `onSkip: fire`), `activation` visibility tracks (`TimelineTarget.OnActivation`, `TimelinePlayer.ObjectActive`), `animation` tracks playing `resource.Animation` clips with `easeIn`/`easeOut` weights and optional `hold`, `control` tracks playing time-synced nested cutscenes (with cycle detection and `MaxNestingDepth`) and deterministic 2D particle definitions (`TimelinePlayer.DrawParticles`, `ActiveParticleEmitters`), and game-registered namespaced track kinds via `cutscene.RegisterTrackKind` (#1632).
- `game/editor`: display `signal` markers (selectable diamond pins and marker inspector), `activation`, `animation` (with blend ramps), `control`, and game-registered custom tracks in the cutscene timeline editor and inspector (#1632).
- `game/tooling/assetcheck`, `game/tooling/refs`: validate activation, animation, control and custom track targets, animation/particle/nested-cutscene files, and recursive nested-cutscene cycles/depth; track and rewrite animation, nested-cutscene and particle references on `game mv` (#1632).

### Changed

- `game/cutscene`: add `Custom map[string]any` (alongside `Animation`, `EaseIn`, `EaseOut`, `Hold`, `Cutscene`, and `Particles`) to `cutscene.Clip`, making `Clip` non-comparable, and relax `cutscene.v2.json`'s `Track.kind` from a closed 5-value enum to allow the new built-in and registered `<namespace>.<name>` kinds (#1632).
