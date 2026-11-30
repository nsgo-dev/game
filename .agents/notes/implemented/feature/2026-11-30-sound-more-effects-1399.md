# Agent Note: The bus effect set covers filters, dynamics, drive and placement

Status: implemented

## Problem

`pkg/sound` offered six bus effects: low-pass, high-pass, delay, reverb, gain and bitcrush, plus the dynamics `Compressor` and `Limiter` that landed with #1399's first part. A game's mix could not shape a band (no EQ, shelf, band-pass or notch), could not drive a signal (no distortion), could not place a stereo source (no panner or width control) and could not add the movement chorus and phaser are for. Teams wrote DSP by hand or shipped a mix that clips and muddies on phone speakers.

## Decision

`BandPass`, `Notch`, `PeakingEQ`, `LowShelf` and `HighShelf` join the existing RBJ biquad in `pkg/sound/dsp.go`, and `EQ` applies a list of peaking bands in order so one bus effect can shape several frequencies. `pkg/sound/dsp_extra.go` adds `Distortion` with three shapes (`DistortionClip`, `DistortionTanh`, `DistortionFold`), `Panner` with an equal-power law, `StereoWidth`, `Chorus`, a four-stage `Phaser`, and a granular `PitchShift`.

All of them keep the package's contract: `ProcessSamples` works in place on interleaved samples, state lives inside the call so one effect value is reusable across calls, and an unusable parameter leaves samples unchanged. `Panner` and `StereoWidth` change nothing on a mono stream, because a mono stream has no second side to move between.

`PitchShift` uses overlapping 40ms Hann grains resampled by the pitch ratio and added at half-grain hops, normalizing by the summed window so amplitude does not depend on the ratio. That keeps the buffer's duration and timing, which a plain resample would not.

## Alternatives considered

- Resample the buffer for `PitchShift`. It is the simplest pitch change, but it changes duration and timing, so a 2-second explosion becomes shorter or longer and the issue's requirement to keep duration is lost.
- A delay-line pitch shifter with two read heads. It tracks a signal continuously, but its crossfade has to be tuned against the buffer length and it adds an audible warble on short effects; grains are simpler and deterministic.
- Implement `Panner` as a plain gain law rather than equal power. A linear law keeps the center at full level but dips 3 dB when the signal moves between channels, which is the audible artifact the equal-power law avoids.
- Extend `pkg/resource` and `pkg/project` YAML unions in the same change. They are a separate format surface with their own validation, schema tags and documentation; they land separately so the runtime API is reviewable on its own.

## Consequences

The package now covers the filter, dynamics, drive, movement and placement families the issue lists, except the compressor's sidechain bus, which needs the mixer to key one group from another and is not in this change. Every effect is exercised on synthetic signals: band gain within a tolerance, notch depth, bounded distortion peaks, panner and width laws, bounded chorus and phaser output, and a pitch measured from zero crossings. The biquad coefficients are the standard RBJ formulas, so a shelf's transition follows `Q` the same way the existing pass filters do. The YAML unions still list the original six, so a bus in `game.yaml` cannot yet name the new effects; that is the remaining part of #1399.
