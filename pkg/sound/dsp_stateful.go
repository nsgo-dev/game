package sound

import "math"

// SidechainEffectInstance is an optional interface an EffectInstance may implement
// to key its processing from another bus's audio in SoftwareMixer.
type SidechainEffectInstance interface {
	EffectInstance
	// SidechainBus returns the name of the bus whose audio keys this effect, or "" for self-keying.
	SidechainBus() string
	// ProcessSidechain transforms block in place using key as the external detector signal.
	// A nil or shorter key treats missing samples as silence.
	ProcessSidechain(block, key []float32)
}

type noopEffectInstance struct{}

func (noopEffectInstance) Process([]float32) {}

type zeroEffectInstance struct{}

func (zeroEffectInstance) Process(block []float32) { clear(block) }

func validStreamConfig(sampleRate, channels int) bool {
	return sampleRate > 0 && channels > 0 && channels <= maxAudioChannels
}

// Instance creates a stateful biquad filter processor that retains filter memory across blocks.
func (b biquadEffect) Instance(sampleRate, channels int) EffectInstance {
	if !validStreamConfig(sampleRate, channels) {
		return noopEffectInstance{}
	}
	coeffs := computeBiquadCoeffs(b, sampleRate)
	if coeffs.bypass {
		return noopEffectInstance{}
	}
	if coeffs.zero {
		return zeroEffectInstance{}
	}
	return &biquadInstance{
		channels: channels,
		c:        coeffs,
		z1:       make([]float64, channels),
		z2:       make([]float64, channels),
	}
}

type biquadInstance struct {
	channels int
	c        biquadCoeffs
	z1, z2   []float64
}

func (b *biquadInstance) Process(block []float32) {
	frames := len(block) / b.channels
	for f := range frames {
		base := f * b.channels
		for ch := range b.channels {
			x := float64(block[base+ch])
			y := b.c.b0*x + b.z1[ch]
			b.z1[ch] = flushDenormal(b.c.b1*x - b.c.a1*y + b.z2[ch])
			b.z2[ch] = flushDenormal(b.c.b2*x - b.c.a2*y)
			block[base+ch] = float32(y)
		}
	}
}

// Instance creates a stateful multi-band EQ processor that retains per-band filter memory across blocks.
func (e eqEffect) Instance(sampleRate, channels int) EffectInstance {
	if !validStreamConfig(sampleRate, channels) {
		return noopEffectInstance{}
	}
	bands := make([]EffectInstance, 0, len(e.bands))
	for _, b := range e.bands {
		if b.GainDB == 0 || !finite(b.GainDB) {
			continue
		}
		inst := eqBandBiquad(b).Instance(sampleRate, channels)
		if _, isNoop := inst.(noopEffectInstance); !isNoop {
			bands = append(bands, inst)
		}
	}
	if len(bands) == 0 {
		return noopEffectInstance{}
	}
	return &eqInstance{bands: bands}
}

type eqInstance struct {
	bands []EffectInstance
}

func (e *eqInstance) Process(block []float32) {
	for _, band := range e.bands {
		band.Process(block)
	}
}

// Instance creates a stateful feedback delay line processor that retains its delay buffer across blocks.
func (d delayEffect) Instance(sampleRate, channels int) EffectInstance {
	if !validStreamConfig(sampleRate, channels) || d.delay <= 0 {
		return noopEffectInstance{}
	}
	wet := clampUnit(d.wet)
	if wet <= 0 {
		return noopEffectInstance{}
	}
	delayFrames := delayFramesFor(d.delay, sampleRate, channels)
	if delayFrames <= 0 {
		return noopEffectInstance{}
	}
	return &delayInstance{
		channels:    channels,
		delayFrames: delayFrames,
		feedback:    clampRange(d.feedback, 0, 0.99),
		wet:         wet,
		dry:         1 - wet,
		buf:         make([]float64, delayFrames*channels),
	}
}

type delayInstance struct {
	channels    int
	delayFrames int
	pos         int
	feedback    float64
	wet, dry    float64
	buf         []float64
}

func (d *delayInstance) Process(block []float32) {
	frames := len(block) / d.channels
	for f := range frames {
		bBase := f * d.channels
		rBase := d.pos * d.channels
		for ch := range d.channels {
			in := float64(block[bBase+ch])
			delayed := d.buf[rBase+ch]
			d.buf[rBase+ch] = flushDenormal(in + delayed*d.feedback)
			block[bBase+ch] = float32(in*d.dry + delayed*d.wet)
		}
		d.pos++
		if d.pos >= d.delayFrames {
			d.pos = 0
		}
	}
}

// Instance creates a stateful Freeverb-style reverb processor that retains its comb and allpass state across blocks.
func (r reverbEffect) Instance(sampleRate, channels int) EffectInstance {
	if !validStreamConfig(sampleRate, channels) {
		return noopEffectInstance{}
	}
	wet := clampUnit(r.wet)
	if wet <= 0 {
		return noopEffectInstance{}
	}
	roomSize := clampUnit(r.roomSize)
	damping := clampUnit(r.damping)

	const (
		fixedGain  = 0.015
		scaleWet   = 3.0
		scaleDamp  = 0.4
		scaleRoom  = 0.28
		offsetRoom = 0.7
		stereoDiff = 23
	)
	feedback := offsetRoom + roomSize*scaleRoom
	damp1 := damping * scaleDamp
	damp2 := 1 - damp1
	rateScale := float64(min(sampleRate, maxEffectiveSampleRate)) / 44100.0

	combs := make([]combFilter, channels*8)
	allpasses := make([]allpassFilter, channels*4)
	for c := range channels {
		spread := 0
		if c%2 == 1 {
			spread = stereoDiff
		}
		for k, base := range freeverbCombTunings {
			n := max(1, int(math.Round(float64(base+spread)*rateScale)))
			combs[c*8+k] = combFilter{buf: make([]float64, n)}
		}
		for k, base := range freeverbAllpassTunings {
			n := max(1, int(math.Round(float64(base+spread)*rateScale)))
			allpasses[c*4+k] = allpassFilter{buf: make([]float64, n)}
		}
	}
	return &reverbInstance{
		channels:  channels,
		fixedGain: fixedGain,
		feedback:  feedback,
		damp1:     damp1,
		damp2:     damp2,
		dry:       1 - wet,
		wetGain:   wet * scaleWet,
		combs:     combs,
		allpasses: allpasses,
	}
}

type reverbInstance struct {
	channels  int
	fixedGain float64
	feedback  float64
	damp1     float64
	damp2     float64
	dry       float64
	wetGain   float64
	combs     []combFilter
	allpasses []allpassFilter
}

func (r *reverbInstance) Process(block []float32) {
	frames := len(block) / r.channels
	for f := range frames {
		base := f * r.channels
		for ch := range r.channels {
			in := float64(block[base+ch])
			scaled := in * r.fixedGain
			var acc float64
			cOff := ch * 8
			for k := range 8 {
				acc += r.combs[cOff+k].process(scaled, r.feedback, r.damp1, r.damp2)
			}
			aOff := ch * 4
			for k := range 4 {
				acc = r.allpasses[aOff+k].process(acc)
			}
			block[base+ch] = float32(in*r.dry + acc*r.wetGain)
		}
	}
}

// Instance creates a stateful gain processor.
func (g gainEffect) Instance(sampleRate, channels int) EffectInstance {
	if !validStreamConfig(sampleRate, channels) || !finite(g.factor) {
		return noopEffectInstance{}
	}
	f32 := float32(g.factor)
	if math.IsNaN(float64(f32)) || math.IsInf(float64(f32), 0) {
		return noopEffectInstance{}
	}
	return gainInstance{factor: f32}
}

type gainInstance struct {
	factor float32
}

func (g gainInstance) Process(block []float32) {
	for i := range block {
		block[i] *= g.factor
	}
}

// Instance creates a stateful bitcrush processor that retains its downsample hold state across blocks.
func (b bitcrushEffect) Instance(sampleRate, channels int) EffectInstance {
	if !validStreamConfig(sampleRate, channels) {
		return noopEffectInstance{}
	}
	quantize := b.bits >= 1 && b.bits < 16
	hold := max(b.downsample, 1)
	if !quantize && hold <= 1 {
		return noopEffectInstance{}
	}
	levels := 1.0
	if quantize {
		levels = math.Exp2(float64(b.bits - 1))
	}
	return &bitcrushInstance{
		channels: channels,
		quantize: quantize,
		levels:   levels,
		hold:     hold,
		held:     make([]float64, channels),
	}
}

type bitcrushInstance struct {
	channels int
	quantize bool
	levels   float64
	hold     int
	frame    int
	held     []float64
}

func (b *bitcrushInstance) Process(block []float32) {
	frames := len(block) / b.channels
	for f := range frames {
		base := f * b.channels
		update := b.frame%b.hold == 0
		for ch := range b.channels {
			if update {
				v := float64(block[base+ch])
				if b.quantize {
					v = math.Round(v*b.levels) / b.levels
				}
				b.held[ch] = v
			}
			block[base+ch] = float32(b.held[ch])
		}
		b.frame++
		if b.frame >= b.hold {
			b.frame = 0
		}
	}
}

// Instance creates a stateful peak compressor (supporting SidechainEffectInstance when sidechain is set).
func (c compressorEffect) Instance(sampleRate, channels int) EffectInstance {
	if !validStreamConfig(sampleRate, channels) || !finite(c.thresholdDB) || !finite(c.ratio) || c.ratio <= 1 || !finite(c.attackMs) || !finite(c.releaseMs) {
		return noopEffectInstance{}
	}
	return &compressorInstance{
		channels:  channels,
		attack:    compressorSmoothing(c.attackMs, sampleRate),
		release:   compressorSmoothing(c.releaseMs, sampleRate),
		threshold: math.Pow(10, clampRange(c.thresholdDB, -300, 300)/20),
		exponent:  1/c.ratio - 1,
		sidechain: c.sidechain,
		env:       make([]float64, channels),
	}
}

type compressorInstance struct {
	channels  int
	attack    float64
	release   float64
	threshold float64
	exponent  float64
	sidechain string
	env       []float64
}

func (c *compressorInstance) SidechainBus() string { return c.sidechain }

func (c *compressorInstance) Process(block []float32) {
	if c.sidechain != "" {
		c.ProcessSidechain(block, nil)
		return
	}
	frames := len(block) / c.channels
	for f := range frames {
		base := f * c.channels
		for ch := range c.channels {
			x := float64(block[base+ch])
			level := math.Abs(x)
			k := c.release
			if level > c.env[ch] {
				k = c.attack
			}
			c.env[ch] = flushDenormal(level + k*(c.env[ch]-level))
			if c.env[ch] > c.threshold {
				block[base+ch] = float32(x * math.Pow(c.env[ch]/c.threshold, c.exponent))
			}
		}
	}
}

func (c *compressorInstance) ProcessSidechain(block, key []float32) {
	if c.sidechain == "" {
		c.Process(block)
		return
	}
	frames := len(block) / c.channels
	keyFrames := len(key) / c.channels
	for f := range frames {
		var level float64
		if f < keyFrames {
			kBase := f * c.channels
			for ch := range c.channels {
				if a := math.Abs(float64(key[kBase+ch])); a > level {
					level = a
				}
			}
		}
		k := c.release
		if level > c.env[0] {
			k = c.attack
		}
		c.env[0] = flushDenormal(level + k*(c.env[0]-level))
		if c.env[0] > c.threshold {
			gain := float32(math.Pow(c.env[0]/c.threshold, c.exponent))
			base := f * c.channels
			for ch := range c.channels {
				block[base+ch] *= gain
			}
		}
	}
}

// Instance creates a stateful limiter processor (hard-clipping for Limiter, true-peak lookahead for LookaheadLimiter).
func (l limiterEffect) Instance(sampleRate, channels int) EffectInstance {
	if !validStreamConfig(sampleRate, channels) {
		return noopEffectInstance{}
	}
	if !l.lookahead {
		if math.IsNaN(l.ceilingDB) || math.IsInf(l.ceilingDB, 1) {
			return noopEffectInstance{}
		}
		ceiling := math.Pow(10, l.ceilingDB/20)
		if !finite(ceiling) {
			return noopEffectInstance{}
		}
		return clipLimiterInstance{ceiling: float32(ceiling)}
	}
	if !finite(l.ceilingDB) || !finite(l.releaseMs) || l.releaseMs < 0 {
		return noopEffectInstance{}
	}
	ceiling := math.Pow(10, l.ceilingDB/20)
	if !finite(ceiling) {
		return noopEffectInstance{}
	}
	if ceiling <= 0 {
		return zeroEffectInstance{}
	}
	return &lookaheadLimiterInstance{
		core:   newLookaheadLimiterCore(ceiling, l.releaseMs, sampleRate, channels),
		inBuf:  make([]float64, channels),
		outBuf: make([]float64, channels),
	}
}

type clipLimiterInstance struct {
	ceiling float32
}

func (l clipLimiterInstance) Process(block []float32) {
	for i, x := range block {
		if x > l.ceiling {
			block[i] = l.ceiling
		} else if x < -l.ceiling {
			block[i] = -l.ceiling
		}
	}
}

type lookaheadLimiterInstance struct {
	core   *lookaheadLimiterCore
	inBuf  []float64
	outBuf []float64
}

func (l *lookaheadLimiterInstance) Process(block []float32) {
	ch := l.core.channels
	frames := len(block) / ch
	for f := range frames {
		base := f * ch
		for c := range ch {
			l.inBuf[c] = float64(block[base+c])
		}
		l.core.stepFrame(l.inBuf, l.outBuf)
		for c := range ch {
			block[base+c] = float32(l.outBuf[c])
		}
	}
}

// Instance creates a stateful distortion processor.
func (d distortionEffect) Instance(sampleRate, channels int) EffectInstance {
	if !validStreamConfig(sampleRate, channels) || !finite(d.driveDB) || !finite(d.mix) {
		return noopEffectInstance{}
	}
	wet := clampUnit(d.mix)
	return distortionInstance{
		shape: d.shape,
		drive: math.Pow(10, clampRange(d.driveDB, -120, 120)/20),
		wet:   wet,
		dry:   1 - wet,
	}
}

type distortionInstance struct {
	shape    DistortionShape
	drive    float64
	wet, dry float64
}

func (d distortionInstance) Process(block []float32) {
	for i, s := range block {
		x := float64(s)
		in := x * d.drive
		var y float64
		switch d.shape {
		case DistortionTanh:
			y = math.Tanh(in)
		case DistortionFold:
			y = foldUnit(in)
		default:
			y = clampRange(in, -1, 1)
		}
		block[i] = float32(x*d.dry + y*d.wet)
	}
}

// Instance creates a stateful equal-power stereo panner processor.
func (p pannerEffect) Instance(sampleRate, channels int) EffectInstance {
	if !p.valid || sampleRate <= 0 || channels != 2 {
		return noopEffectInstance{}
	}
	theta := (p.pan + 1) * math.Pi / 4
	return pannerInstance{
		left:  float32(math.Cos(theta)),
		right: float32(math.Sin(theta)),
	}
}

type pannerInstance struct {
	left, right float32
}

func (p pannerInstance) Process(block []float32) {
	for i := 0; i+1 < len(block); i += 2 {
		block[i] *= p.left
		block[i+1] *= p.right
	}
}

// Instance creates a stateful mid/side stereo width processor.
func (w stereoWidthEffect) Instance(sampleRate, channels int) EffectInstance {
	if !w.valid || sampleRate <= 0 || channels != 2 {
		return noopEffectInstance{}
	}
	return stereoWidthInstance{width: float32(w.width)}
}

type stereoWidthInstance struct {
	width float32
}

func (w stereoWidthInstance) Process(block []float32) {
	for i := 0; i+1 < len(block); i += 2 {
		left, right := block[i], block[i+1]
		mid := (left + right) * 0.5
		side := (left - right) * 0.5 * w.width
		block[i] = mid + side
		block[i+1] = mid - side
	}
}

// Instance creates a stateful modulated-delay chorus processor that retains its delay ring and LFO phase across blocks.
func (c chorusEffect) Instance(sampleRate, channels int) EffectInstance {
	if !validStreamConfig(sampleRate, channels) || !finite(c.rateHz) || c.rateHz <= 0 || !finite(c.depthMs) || !finite(c.mix) {
		return noopEffectInstance{}
	}
	wet := clampUnit(c.mix)
	if wet <= 0 {
		return noopEffectInstance{}
	}
	sr := float64(min(sampleRate, maxEffectiveSampleRate))
	baseDelay := 0.02 * sr
	depth := clampRange(c.depthMs, 0, maxChorusDepthMs) / 1000.0 * sr
	ringFrames := min(int(math.Ceil(baseDelay+depth))+4, max(8, maxDelaySamples/channels))
	if maxDelay := float64(ringFrames - 2); baseDelay > maxDelay {
		baseDelay = maxDelay
	}
	return &chorusInstance{
		channels:   channels,
		ringFrames: ringFrames,
		baseDelay:  baseDelay,
		depth:      depth,
		wet:        wet,
		dry:        1 - wet,
		phaseInc:   c.rateHz / float64(sampleRate),
		ring:       make([]float64, ringFrames*channels),
	}
}

type chorusInstance struct {
	channels   int
	ringFrames int
	writePos   int
	baseDelay  float64
	depth      float64
	wet, dry   float64
	phase      float64
	phaseInc   float64
	ring       []float64
}

func (c *chorusInstance) Process(block []float32) {
	frames := len(block) / c.channels
	maxDelay := float64(c.ringFrames - 2)
	for f := range frames {
		bBase := f * c.channels
		wBase := c.writePos * c.channels
		for ch := range c.channels {
			c.ring[wBase+ch] = float64(block[bBase+ch])
		}
		d := c.baseDelay + c.depth*(0.5+0.5*math.Sin(2*math.Pi*c.phase))
		if d > maxDelay {
			d = maxDelay
		}
		readPos := float64(c.writePos) - d
		for readPos < 0 {
			readPos += float64(c.ringFrames)
		}
		i0 := int(readPos)
		frac := readPos - float64(i0)
		if i0 >= c.ringFrames {
			i0 %= c.ringFrames
		}
		i1 := i0 + 1
		if i1 >= c.ringFrames {
			i1 = 0
		}
		off0 := i0 * c.channels
		off1 := i1 * c.channels
		for ch := range c.channels {
			in := c.ring[wBase+ch]
			delayed := c.ring[off0+ch]*(1-frac) + c.ring[off1+ch]*frac
			block[bBase+ch] = float32(in*c.dry + delayed*c.wet)
		}
		c.writePos++
		if c.writePos >= c.ringFrames {
			c.writePos = 0
		}
		c.phase += c.phaseInc
		c.phase -= math.Floor(c.phase)
	}
}

// Instance creates a stateful four-stage all-pass phaser processor that retains filter memory and LFO phase across blocks.
func (p phaserEffect) Instance(sampleRate, channels int) EffectInstance {
	if !validStreamConfig(sampleRate, channels) || !finite(p.rateHz) || p.rateHz <= 0 || !finite(p.mix) || !finite(p.feedback) {
		return noopEffectInstance{}
	}
	wet := clampUnit(p.mix)
	if wet <= 0 {
		return noopEffectInstance{}
	}
	const stages = 4
	return &phaserInstance{
		channels:   channels,
		sampleRate: sampleRate,
		wet:        wet,
		dry:        1 - wet,
		feedback:   clampRange(p.feedback, 0, 0.9),
		phaseInc:   p.rateHz / float64(sampleRate),
		x1:         make([]float64, stages*channels),
		y1:         make([]float64, stages*channels),
		last:       make([]float64, channels),
	}
}

type phaserInstance struct {
	channels   int
	sampleRate int
	wet, dry   float64
	feedback   float64
	phase      float64
	phaseInc   float64
	x1, y1     []float64
	last       []float64
}

func (p *phaserInstance) Process(block []float32) {
	const stages = 4
	frames := len(block) / p.channels
	sr := float64(p.sampleRate)
	maxFC := 0.499 * sr
	for f := range frames {
		fc := 400 + 1200*(0.5+0.5*math.Sin(2*math.Pi*p.phase))
		if fc > maxFC {
			fc = maxFC
		}
		tan := math.Tan(math.Pi * fc / sr)
		a := (1 - tan) / (1 + tan)
		base := f * p.channels
		for ch := range p.channels {
			drySample := float64(block[base+ch])
			x := drySample + p.feedback*p.last[ch]
			for stage := range stages {
				i := stage*p.channels + ch
				y := flushDenormal(-a*x + p.x1[i] + a*p.y1[i])
				p.x1[i], p.y1[i] = x, y
				x = y
			}
			p.last[ch] = x
			block[base+ch] = float32(drySample*p.dry + x*p.wet)
		}
		p.phase += p.phaseInc
		p.phase -= math.Floor(p.phase)
	}
}

// Instance creates a stateful duration-preserving granular pitch shifter using two complementary Hann-windowed delay taps.
func (p pitchShiftEffect) Instance(sampleRate, channels int) EffectInstance {
	if !validStreamConfig(sampleRate, channels) || !finite(p.semitones) || p.semitones == 0 {
		return noopEffectInstance{}
	}
	semitones := clampRange(p.semitones, -48, 48)
	ratio := math.Pow(2, semitones/12)
	sr := min(sampleRate, maxEffectiveSampleRate)
	grain := int(0.040 * float64(sr))
	if grain < 64 {
		grain = 64
	}
	if grain%2 != 0 {
		grain++
	}
	ringFrames := grain + 4
	return &pitchShiftInstance{
		channels:   channels,
		grain:      grain,
		ringFrames: ringFrames,
		phaseInc:   (1.0 - ratio) / float64(grain),
		ring:       make([]float64, ringFrames*channels),
	}
}

type pitchShiftInstance struct {
	channels   int
	grain      int
	ringFrames int
	writePos   int
	phase      float64
	phaseInc   float64
	ring       []float64
}

func (p *pitchShiftInstance) readTap(delay float64, ch int) float64 {
	pos := float64(p.writePos) - delay
	for pos < 0 {
		pos += float64(p.ringFrames)
	}
	i0 := int(pos)
	frac := pos - float64(i0)
	if i0 >= p.ringFrames {
		i0 %= p.ringFrames
	}
	i1 := i0 + 1
	if i1 >= p.ringFrames {
		i1 = 0
	}
	return p.ring[i0*p.channels+ch]*(1-frac) + p.ring[i1*p.channels+ch]*frac
}

func (p *pitchShiftInstance) Process(block []float32) {
	frames := len(block) / p.channels
	grainF := float64(p.grain)
	for f := range frames {
		bBase := f * p.channels
		wBase := p.writePos * p.channels
		for ch := range p.channels {
			p.ring[wBase+ch] = float64(block[bBase+ch])
		}
		pA := p.phase
		pB := pA + 0.5
		if pB >= 1 {
			pB -= 1
		}
		wA := 0.5 - 0.5*math.Cos(2*math.Pi*pA)
		wB := 1.0 - wA
		dA := 1.0 + pA*grainF
		dB := 1.0 + pB*grainF
		for ch := range p.channels {
			sA := p.readTap(dA, ch)
			sB := p.readTap(dB, ch)
			block[bBase+ch] = float32(wA*sA + wB*sB)
		}
		p.writePos++
		if p.writePos >= p.ringFrames {
			p.writePos = 0
		}
		p.phase += p.phaseInc
		p.phase -= math.Floor(p.phase)
	}
}
