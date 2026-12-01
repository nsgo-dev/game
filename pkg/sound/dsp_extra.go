package sound

import "math"

// DistortionShape is the transfer curve Distortion applies.
type DistortionShape int

const (
	// DistortionClip hard-clips the driven signal at full scale.
	DistortionClip DistortionShape = iota
	// DistortionTanh saturates the driven signal smoothly.
	DistortionTanh
	// DistortionFold reflects the driven signal back from full scale instead of clipping it.
	DistortionFold
)

type distortionEffect struct {
	shape   DistortionShape
	driveDB float64
	mix     float64
}

// Distortion returns an overdrive effect that drives every sample by driveDB before shaping it with shape and mixing the result with the dry signal by mix, clamped to [0, 1]: clip hard-clips at full scale, tanh saturates smoothly and fold reflects back at full scale. A non-finite parameter leaves samples unchanged.
func Distortion(shape DistortionShape, driveDB, mix float64) BusEffect {
	return distortionEffect{shape: shape, driveDB: driveDB, mix: mix}
}

func (d distortionEffect) ProcessSamples(samples []float64, sampleRate, channels int) {
	if sampleRate <= 0 || channels <= 0 || len(samples) < channels || !finite(d.driveDB) || !finite(d.mix) {
		return
	}
	drive := math.Pow(10, clampRange(d.driveDB, -120, 120)/20)
	wet := clampUnit(d.mix)
	for i, x := range samples {
		in := x * drive
		var y float64
		switch d.shape {
		case DistortionTanh:
			y = math.Tanh(in)
		case DistortionFold:
			y = foldUnit(in)
		default:
			y = clampRange(in, -1, 1)
		}
		samples[i] = x*(1-wet) + y*wet
	}
}

// foldUnit reflects v into [-1, 1] like a triangle wave, so a louder input folds back instead of clipping.
func foldUnit(v float64) float64 {
	if !finite(v) {
		return 0
	}
	v = math.Mod(v+1, 4)
	if v < 0 {
		v += 4
	}
	if v <= 2 {
		return v - 1
	}
	return 3 - v
}

type pannerEffect struct {
	pan   float64
	valid bool
}

// Panner returns an equal-power stereo panner: pan -1 keeps the left channel, +1 the right, and 0 attenuates both by 3 dB. Mono samples and non-finite pan values leave samples unchanged.
func Panner(pan float64) BusEffect {
	if !finite(pan) {
		return pannerEffect{}
	}
	return pannerEffect{pan: clampRange(pan, -1, 1), valid: true}
}

func (p pannerEffect) ProcessSamples(samples []float64, sampleRate, channels int) {
	if !p.valid || sampleRate <= 0 || channels != 2 || len(samples) < 2 {
		return
	}
	theta := (p.pan + 1) * math.Pi / 4
	left, right := math.Cos(theta), math.Sin(theta)
	for i := 0; i+1 < len(samples); i += 2 {
		samples[i] *= left
		samples[i+1] *= right
	}
}

type stereoWidthEffect struct {
	width float64
	valid bool
}

// StereoWidth widens or narrows a stereo signal around its mid channel: 0 collapses it to mono, 1 leaves it unchanged and 2 doubles the side signal. Mono samples and non-finite widths leave samples unchanged.
func StereoWidth(width float64) BusEffect {
	if !finite(width) {
		return stereoWidthEffect{}
	}
	return stereoWidthEffect{width: clampRange(width, 0, 4), valid: true}
}

func (w stereoWidthEffect) ProcessSamples(samples []float64, sampleRate, channels int) {
	if !w.valid || sampleRate <= 0 || channels != 2 || len(samples) < 2 {
		return
	}
	for i := 0; i+1 < len(samples); i += 2 {
		left, right := samples[i], samples[i+1]
		mid, side := (left+right)/2, (left-right)/2
		samples[i] = mid + side*w.width
		samples[i+1] = mid - side*w.width
	}
}

const maxChorusDepthMs = 1000.0

type chorusEffect struct {
	rateHz  float64
	depthMs float64
	mix     float64
}

// Chorus returns a modulated-delay chorus: a wet copy of the signal is read rateHz times a second from a delay sweeping around 20ms by depthMs, mixed with the dry signal by mix. A non-positive or non-finite rate, or a non-finite mix, leaves samples unchanged; a negative depth counts as 0.
func Chorus(rateHz, depthMs, mix float64) BusEffect {
	return chorusEffect{rateHz: rateHz, depthMs: depthMs, mix: mix}
}

func (c chorusEffect) ProcessSamples(samples []float64, sampleRate, channels int) {
	if sampleRate <= 0 || channels <= 0 || len(samples) < channels || !finite(c.rateHz) || c.rateHz <= 0 || !finite(c.depthMs) || !finite(c.mix) {
		return
	}
	dry := append([]float64(nil), samples...)
	frames := len(samples) / channels
	base := 0.02 * float64(sampleRate)
	depth := clampRange(c.depthMs, 0, maxChorusDepthMs) / 1000 * float64(sampleRate)
	wet := clampUnit(c.mix)
	phaseInc := c.rateHz / float64(sampleRate)
	var phase float64
	for f := range frames {
		d := base + depth*(0.5+0.5*math.Sin(2*math.Pi*phase))
		for c := range channels {
			idx := f*channels + c
			samples[idx] = dry[idx]*(1-wet) + interpSample(dry, frames, channels, c, float64(f)-d)*wet
		}
		phase += phaseInc
		phase -= math.Floor(phase)
	}
}

// interpSample reads frame pos of channel c from frames interleaved by channels, interpolating between whole frames and returning 0 before the buffer starts and the last sample past its end.
func interpSample(samples []float64, frames, channels, c int, pos float64) float64 {
	i := int(math.Floor(pos))
	frac := pos - float64(i)
	if i < 0 {
		return 0
	}
	if i >= frames {
		return samples[(frames-1)*channels+c]
	}
	next := i + 1
	if next >= frames {
		return samples[i*channels+c]
	}
	return samples[i*channels+c]*(1-frac) + samples[next*channels+c]*frac
}

type phaserEffect struct {
	rateHz, mix, feedback float64
}

// Phaser returns a four-stage all-pass phaser: the stages' corner frequency sweeps between 400 Hz and 1600 Hz rateHz times a second, the wet output feeds back by feedback clamped to [0, 0.9] and the result mixes with the dry signal by mix. A non-positive or non-finite rate, or a non-finite mix or feedback, leaves samples unchanged.
func Phaser(rateHz, mix, feedback float64) BusEffect {
	return phaserEffect{rateHz: rateHz, mix: mix, feedback: feedback}
}

func (p phaserEffect) ProcessSamples(samples []float64, sampleRate, channels int) {
	if sampleRate <= 0 || channels <= 0 || len(samples) < channels || !finite(p.rateHz) || p.rateHz <= 0 || !finite(p.mix) || !finite(p.feedback) {
		return
	}
	dry := append([]float64(nil), samples...)
	const stages = 4
	x1 := make([]float64, stages*channels)
	y1 := make([]float64, stages*channels)
	last := make([]float64, channels)
	feedback := clampRange(p.feedback, 0, 0.9)
	wet := clampUnit(p.mix)
	frames := len(samples) / channels
	phaseInc := p.rateHz / float64(sampleRate)
	var phase float64
	for f := range frames {
		fc := 400 + 1200*(0.5+0.5*math.Sin(2*math.Pi*phase))
		tan := math.Tan(math.Pi * min(fc, 0.499*float64(sampleRate)) / float64(sampleRate))
		a := (1 - tan) / (1 + tan)
		for c := range channels {
			idx := f*channels + c
			x := dry[idx] + feedback*last[c]
			for stage := range stages {
				i := stage*channels + c
				y := flushDenormal(-a*x + x1[i] + a*y1[i])
				x1[i], y1[i] = x, y
				x = y
			}
			last[c] = x
			samples[idx] = dry[idx]*(1-wet) + x*wet
		}
		phase += phaseInc
		phase -= math.Floor(phase)
	}
}

type pitchShiftEffect struct{ semitones float64 }

// PitchShift returns a granular pitch shifter that retunes the signal by semitones without changing its duration: 40ms Hann-windowed grains are resampled by the ratio and overlap-added by half a grain, so the output length and timing stay the same. A zero or non-finite shift leaves samples unchanged.
func PitchShift(semitones float64) BusEffect { return pitchShiftEffect{semitones: semitones} }

func (p pitchShiftEffect) ProcessSamples(samples []float64, sampleRate, channels int) {
	if sampleRate <= 0 || channels <= 0 || len(samples) < channels || !finite(p.semitones) || p.semitones == 0 {
		return
	}
	semitones := clampRange(p.semitones, -48, 48)
	ratio := math.Pow(2, semitones/12)
	frames := len(samples) / channels
	sr := min(sampleRate, maxEffectiveSampleRate)
	grain := int(0.040 * float64(sr))
	if grain < 16 {
		grain = 16
	}
	hop := grain / 2
	dry := append([]float64(nil), samples...)
	out := make([]float64, len(samples))
	weights := make([]float64, frames)
	for start := 0; start < frames; start += hop {
		for j := range grain {
			idx := start + j
			if idx >= frames {
				break
			}
			pos := float64(start) + float64(j)*ratio
			w := 0.5 - 0.5*math.Cos(2*math.Pi*float64(j)/float64(grain))
			for c := range channels {
				out[idx*channels+c] += w * interpSample(dry, frames, channels, c, pos)
			}
			weights[idx] += w
		}
	}
	for f := range frames {
		w := weights[f]
		if w <= 1e-9 {
			continue
		}
		for c := range channels {
			idx := f*channels + c
			samples[idx] = (out[idx] + dry[idx]*max(0, 1-w)) / max(1, w)
		}
	}
}
