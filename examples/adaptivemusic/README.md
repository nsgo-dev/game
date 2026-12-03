# Adaptive Music

**Adaptive Music** demonstrates `resource.Music` and `sound.Mixer.Interactive` in a live scene switching between exploration and combat music:

- **Bar-synced transition via stinger** (`Space` or `C`): queues a switch from `explore` to `combat` on the next bar downbeat, fading out exploration while playing `sting` once and starting both `combat` stems (`combat_drums.wav` and `combat_lead.wav`) in sample-accurate lockstep.
- **Return to exploration** (`Space` or `E`): queues a bar-synced crossfade back to `explore`.
- **Layered stem mixing** (`L`): smoothly fades the combat lead stem in or out over 400 ms (`FadeStemVolume`) while keeping both stems locked in phase.
- **Beat and bar callbacks**: `OnBeat` and `OnBar` drive the live beat-pulse visualizer on the canvas.

## Run and test

From `examples/adaptivemusic/`:

```sh
go tool nsgo dev
go tool nsgo test ./...
go tool nsgo check -target macos,windows,linux,android,web
```
