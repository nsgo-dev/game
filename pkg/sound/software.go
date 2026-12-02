package sound

import (
	"math"
	"slices"
)

// EffectInstance processes one software-mixer stream and retains state between blocks.
type EffectInstance interface{ Process(block []float32) }

// StatefulBusEffect optionally creates a stateful stream processor for a sample rate and channel count.
type StatefulBusEffect interface {
	BusEffect
	Instance(sampleRate, channels int) EffectInstance
}

// SoftwareOptions configures an in-memory software mixer renderer.
type SoftwareOptions struct {
	SampleRate int
	Channels   int
}

type busSend struct {
	target string
	amount float32
}

// SoftwareMixer mixes interleaved float32 voices through named effect chains on the engine goroutine.
type SoftwareMixer struct {
	sampleRate, channels int
	buses                map[string][]EffectInstance
	sends                map[string][]busSend
	scratch              []float32
	voiceScratch         []float32
	sendScratch          []float32
	taps                 map[string][]float32
	order                []string
	knownOrder           map[string]struct{}
	orderDirty           bool
	extra                []string
}

// NewSoftwareMixer creates a deterministic CPU mixer. Defaults are 48000 Hz stereo.
func NewSoftwareMixer(opts SoftwareOptions) *SoftwareMixer {
	if opts.SampleRate <= 0 {
		opts.SampleRate = 48000
	}
	if opts.Channels <= 0 {
		opts.Channels = 2
	}
	return &SoftwareMixer{
		sampleRate: opts.SampleRate,
		channels:   opts.Channels,
		buses:      map[string][]EffectInstance{},
		sends:      map[string][]busSend{},
		taps:       map[string][]float32{},
		knownOrder: map[string]struct{}{},
	}
}

// SetBusSend configures an auxiliary post-effect send from bus to sendBus at amount in [0, 1].
// Setting amount <= 0 or NaN removes the send; self-sends (bus == sendBus) are ignored to prevent feedback loops.
func (m *SoftwareMixer) SetBusSend(bus, sendBus string, amount float32) {
	if m == nil || bus == "" || sendBus == "" || bus == sendBus {
		return
	}
	if m.sends == nil {
		m.sends = map[string][]busSend{}
	}
	amt := sanitizeDuckAmount(amount)
	list := m.sends[bus]
	idx := slices.IndexFunc(list, func(s busSend) bool { return s.target == sendBus })
	if amt <= 0 {
		if idx >= 0 {
			list = slices.Delete(list, idx, idx+1)
			if len(list) == 0 {
				delete(m.sends, bus)
			} else {
				m.sends[bus] = list
			}
		}
		return
	}
	if idx >= 0 {
		list[idx].amount = amt
		m.sends[bus] = list
		return
	}
	list = append(list, busSend{target: sendBus, amount: amt})
	slices.SortFunc(list, func(a, b busSend) int {
		if a.target < b.target {
			return -1
		}
		if a.target > b.target {
			return 1
		}
		return 0
	})
	m.sends[bus] = list
}

// BusSend returns the configured auxiliary send amount in [0, 1] from bus to sendBus, or 0 if unset.
func (m *SoftwareMixer) BusSend(bus, sendBus string) float32 {
	if m == nil || len(m.sends) == 0 {
		return 0
	}
	for _, s := range m.sends[bus] {
		if s.target == sendBus {
			return s.amount
		}
	}
	return 0
}

// SoftwareVoice applies per-playback gain, equal-power stereo panning, and a live stateful
// distance low-pass filter to interleaved float32 PCM blocks with zero per-block heap allocations.
type SoftwareVoice struct {
	sampleRate int
	channels   int
	gain       float32
	pan        float32
	cutoffHz   float32
	filterOn   bool
	zeroOut    bool
	coeffs     biquadCoeffs
	z1, z2     []float64
}

// NewSoftwareVoice creates a stateful per-playback voice processor for sampleRate and channels.
func NewSoftwareVoice(sampleRate, channels int) *SoftwareVoice {
	if sampleRate <= 0 {
		sampleRate = 48000
	}
	if channels <= 0 {
		channels = 2
	}
	if channels > maxAudioChannels {
		channels = maxAudioChannels
	}
	return &SoftwareVoice{
		sampleRate: sampleRate,
		channels:   channels,
		gain:       1,
		z1:         make([]float64, channels),
		z2:         make([]float64, channels),
	}
}

// NewVoice creates a SoftwareVoice matching m's sample rate and channel count.
func (m *SoftwareMixer) NewVoice() *SoftwareVoice {
	if m == nil {
		return NewSoftwareVoice(48000, 2)
	}
	return NewSoftwareVoice(m.sampleRate, m.channels)
}

// SetGain sets the voice's linear gain multiplier (>= 0; NaN or negative clamps to 0).
func (v *SoftwareVoice) SetGain(gain float32) {
	if v == nil {
		return
	}
	if gain != gain || gain < 0 || math.IsInf(float64(gain), 0) {
		v.gain = 0
		return
	}
	v.gain = gain
}

// Gain returns the voice's current gain multiplier.
func (v *SoftwareVoice) Gain() float32 {
	if v == nil {
		return 0
	}
	return v.gain
}

// SetPan sets the voice's stereo pan in [-1, 1] (-1 full left, 0 center, +1 full right).
func (v *SoftwareVoice) SetPan(pan float32) {
	if v == nil {
		return
	}
	v.pan = clampPan(pan)
}

// Pan returns the voice's current stereo pan in [-1, 1].
func (v *SoftwareVoice) Pan() float32 {
	if v == nil {
		return 0
	}
	return v.pan
}

// SetCutoffHz updates the voice's live low-pass filter cutoff frequency in hertz without resetting
// filter delay state, so distance low-pass filtering sweeps smoothly as a source moves.
// Setting hz <= 0, non-finite, or >= Nyquist bypasses the filter cleanly.
func (v *SoftwareVoice) SetCutoffHz(hz float32) {
	if v == nil {
		return
	}
	f := float64(hz)
	if !(f > 0) || math.IsNaN(f) || math.IsInf(f, 0) {
		if v.filterOn || v.zeroOut {
			clear(v.z1)
			clear(v.z2)
		}
		v.cutoffHz = 0
		v.filterOn = false
		v.zeroOut = false
		return
	}
	if v.cutoffHz == hz && (v.filterOn || v.zeroOut) {
		return
	}
	c := computeBiquadCoeffs(biquadEffect{kind: biquadLowPass, cutoffHz: f, q: 0}, v.sampleRate)
	if c.bypass {
		if v.filterOn || v.zeroOut {
			clear(v.z1)
			clear(v.z2)
		}
		v.cutoffHz = 0
		v.filterOn = false
		v.zeroOut = false
		return
	}
	v.cutoffHz = hz
	if c.zero {
		clear(v.z1)
		clear(v.z2)
		v.filterOn = false
		v.zeroOut = true
		return
	}
	v.coeffs = c
	v.filterOn = true
	v.zeroOut = false
}

// CutoffHz returns the voice's current low-pass cutoff frequency in hertz (0 when bypassed).
func (v *SoftwareVoice) CutoffHz() float32 {
	if v == nil {
		return 0
	}
	return v.cutoffHz
}

// Reset clears the voice's internal filter memory.
func (v *SoftwareVoice) Reset() {
	if v == nil {
		return
	}
	clear(v.z1)
	clear(v.z2)
}

// Process applies the voice's gain, stereo pan (for 2-channel blocks), and low-pass filter in place.
func (v *SoftwareVoice) Process(block []float32) {
	if v == nil || len(block) == 0 || v.channels <= 0 || len(block)%v.channels != 0 {
		return
	}
	if v.zeroOut || v.gain == 0 {
		clear(block)
		return
	}
	frames := len(block) / v.channels
	if v.channels == 2 && v.pan != 0 {
		// Equal-power stereo panning with center-unity normalization (sqrt(2) * cos/sin at pan=0 => 1).
		angle := (float64(v.pan) + 1) * (math.Pi * 0.25)
		leftG := float32(math.Cos(angle)*math.Sqrt2) * v.gain
		rightG := float32(math.Sin(angle)*math.Sqrt2) * v.gain
		for f := range frames {
			i := f * 2
			block[i] *= leftG
			block[i+1] *= rightG
		}
	} else if v.gain != 1 {
		g := v.gain
		for i := range block {
			block[i] *= g
		}
	}
	if !v.filterOn {
		return
	}
	c := v.coeffs
	for f := range frames {
		base := f * v.channels
		for ch := range v.channels {
			x := float64(block[base+ch])
			y := c.b0*x + v.z1[ch]
			v.z1[ch] = flushDenormal(c.b1*x - c.a1*y + v.z2[ch])
			v.z2[ch] = flushDenormal(c.b2*x - c.a2*y)
			block[base+ch] = float32(y)
		}
	}
}

// MixVoice processes src through voice (applying per-playback gain, stereo pan, and distance low-pass)
// and then mixes the result through bus (and any configured bus sends) into dst without modifying src.
func (m *SoftwareMixer) MixVoice(dst, src []float32, bus string, voice *SoftwareVoice) {
	if m == nil || len(dst) < len(src) || len(src) == 0 || len(src)%m.channels != 0 {
		return
	}
	if voice == nil {
		m.Mix(dst, src, bus)
		return
	}
	m.voiceScratch = append(m.voiceScratch[:0], src...)
	voice.Process(m.voiceScratch)
	m.Mix(dst, m.voiceScratch, bus)
}

// SetBusEffects replaces a bus's effects with one instance per effect of chain that implements StatefulBusEffect (including every built-in effect).
// Custom effects that only implement offline BusEffect are skipped.
func (m *SoftwareMixer) SetBusEffects(bus string, chain EffectChain) {
	inst := make([]EffectInstance, 0, len(chain))
	for _, fx := range chain {
		if f, ok := fx.(StatefulBusEffect); ok && f != nil {
			inst = append(inst, f.Instance(m.sampleRate, m.channels))
		}
	}
	m.buses[bus] = inst
	m.orderDirty = true
}

// ResetSidechain clears all recorded bus taps used as sidechain keys by subsequent Mix calls.
func (m *SoftwareMixer) ResetSidechain() {
	for bus, tap := range m.taps {
		m.taps[bus] = tap[:0]
	}
}

// Mix adds samples into dst after processing src through a bus. Buffers are interleaved float32.
// Effects implementing SidechainEffectInstance read the most recently mixed block of their sidechain bus, and bus's processed output is recorded for downstream sidechains.
// It does nothing when dst is shorter than src or src does not hold whole frames.
func (m *SoftwareMixer) Mix(dst, src []float32, bus string) {
	if len(dst) < len(src) || len(src) == 0 {
		return
	}
	if len(src)%m.channels != 0 {
		return
	}
	m.scratch = append(m.scratch[:0], src...)
	for _, fx := range m.buses[bus] {
		if fx == nil {
			continue
		}
		if sc, ok := fx.(SidechainEffectInstance); ok {
			if keyBus := sc.SidechainBus(); keyBus != "" {
				key := m.taps[keyBus]
				if len(key) > len(m.scratch) {
					key = key[:len(m.scratch)]
				}
				sc.ProcessSidechain(m.scratch, key)
				continue
			}
		}
		fx.Process(m.scratch)
	}
	if m.taps == nil {
		m.taps = map[string][]float32{}
	}
	m.taps[bus] = append(m.taps[bus][:0], m.scratch...)
	for i, v := range m.scratch {
		dst[i] += v
	}
	if sends := m.sends[bus]; len(sends) > 0 {
		for _, send := range sends {
			if send.amount <= 0 || send.target == "" || send.target == bus {
				continue
			}
			m.sendScratch = append(m.sendScratch[:0], m.scratch...)
			for i := range m.sendScratch {
				m.sendScratch[i] *= send.amount
			}
			for _, fx := range m.buses[send.target] {
				if fx == nil {
					continue
				}
				if sc, ok := fx.(SidechainEffectInstance); ok {
					if keyBus := sc.SidechainBus(); keyBus != "" {
						key := m.taps[keyBus]
						if len(key) > len(m.sendScratch) {
							key = key[:len(m.sendScratch)]
						}
						sc.ProcessSidechain(m.sendScratch, key)
						continue
					}
				}
				fx.Process(m.sendScratch)
			}
			for i, v := range m.sendScratch {
				dst[i] += v
			}
		}
	}
}

// MixBuses mixes one audio block across all supplied buses into dst in deterministic topological sidechain order (key buses before keyed buses, ties broken alphabetically).
// Buses omitted from inputs (or with empty slices) clear their sidechain tap so keyed compressors release smoothly.
func (m *SoftwareMixer) MixBuses(dst []float32, inputs map[string][]float32) {
	if len(dst) == 0 || len(dst)%m.channels != 0 {
		return
	}
	if m.orderDirty {
		m.rebuildOrder()
	}
	for _, bus := range m.order {
		src := inputs[bus]
		if len(src) == 0 || len(src) > len(dst) || len(src)%m.channels != 0 {
			if tap, ok := m.taps[bus]; ok {
				m.taps[bus] = tap[:0]
			}
			continue
		}
		m.Mix(dst, src, bus)
	}
	m.extra = m.extra[:0]
	for bus, src := range inputs {
		if len(src) == 0 {
			continue
		}
		if _, ok := m.knownOrder[bus]; !ok {
			m.extra = append(m.extra, bus)
		}
	}
	if len(m.extra) > 1 {
		slices.Sort(m.extra)
	}
	for _, bus := range m.extra {
		m.Mix(dst, inputs[bus], bus)
	}
}

func (m *SoftwareMixer) rebuildOrder() {
	m.orderDirty = false
	clear(m.knownOrder)
	// Collect all configured buses and all sidechain source buses.
	nodes := map[string]struct{}{}
	deps := map[string]map[string]struct{}{} // keyedBus -> set of keyBuses it depends on
	rdeps := map[string][]string{}           // keyBus -> keyedBuses depending on it
	for bus, chain := range m.buses {
		nodes[bus] = struct{}{}
		for _, fx := range chain {
			sc, ok := fx.(SidechainEffectInstance)
			if !ok || sc == nil {
				continue
			}
			keyBus := sc.SidechainBus()
			if keyBus == "" || keyBus == bus {
				continue
			}
			nodes[keyBus] = struct{}{}
			if deps[bus] == nil {
				deps[bus] = map[string]struct{}{}
			}
			if _, exists := deps[bus][keyBus]; !exists {
				deps[bus][keyBus] = struct{}{}
				rdeps[keyBus] = append(rdeps[keyBus], bus)
			}
		}
	}
	inDeg := make(map[string]int, len(nodes))
	ready := make([]string, 0, len(nodes))
	for n := range nodes {
		d := len(deps[n])
		inDeg[n] = d
		if d == 0 {
			ready = append(ready, n)
		}
	}
	slices.Sort(ready)
	m.order = m.order[:0]
	for len(ready) > 0 {
		cur := ready[0]
		ready = ready[1:]
		m.order = append(m.order, cur)
		m.knownOrder[cur] = struct{}{}
		for _, next := range rdeps[cur] {
			inDeg[next]--
			if inDeg[next] == 0 {
				ready = append(ready, next)
			}
		}
		slices.Sort(ready)
	}
	// If a cycle was configured manually, append remaining nodes deterministically.
	if len(m.order) < len(nodes) {
		rem := make([]string, 0, len(nodes)-len(m.order))
		for n := range nodes {
			if _, ok := m.knownOrder[n]; !ok {
				rem = append(rem, n)
			}
		}
		slices.Sort(rem)
		for _, n := range rem {
			m.order = append(m.order, n)
			m.knownOrder[n] = struct{}{}
		}
	}
}

// SampleRate returns the sample rate in hertz the mixer's effect instances were created for.
func (m *SoftwareMixer) SampleRate() int { return m.sampleRate }

// Channels returns the number of interleaved channels the mixer writes.
func (m *SoftwareMixer) Channels() int { return m.channels }
