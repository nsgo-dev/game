# Effect playback screenshots

| File | Kind | Author | License |
| --- | --- | --- | --- |
| `before.png` | The explosion's flash emitter alone, the only particle a scene object could play before effect files | NSGo Game contributors | [Apache-2.0](../../../LICENSE) |
| `after.png` | The four-emitter explosion effect at 300 ms, with its flash, sparks, debris and smoke at staggered delays and the spark color curve driven by the `spark` parameter | NSGo Game contributors | [Apache-2.0](../../../LICENSE) |

`before.particles.yaml` and `explosion.effect.yaml` are the emitter and effect files the pair plays, and `TestEffectPlaybackScreenshots` in `pkg/particles` regenerates both PNGs from them with the software rasterizer: `UPDATE_GOLDEN=1 go test ./pkg/particles -run TestEffectPlaybackScreenshots`.
