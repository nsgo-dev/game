package sound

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

// SoftwareMixer mixes interleaved float32 voices through named effect chains on the engine goroutine.
type SoftwareMixer struct {
	sampleRate, channels int
	buses                map[string][]EffectInstance
	scratch              []float32
}

// NewSoftwareMixer creates a deterministic CPU mixer. Defaults are 48000 Hz stereo.
func NewSoftwareMixer(opts SoftwareOptions) *SoftwareMixer {
	if opts.SampleRate <= 0 {
		opts.SampleRate = 48000
	}
	if opts.Channels <= 0 {
		opts.Channels = 2
	}
	return &SoftwareMixer{sampleRate: opts.SampleRate, channels: opts.Channels, buses: map[string][]EffectInstance{}}
}

// SetBusEffects replaces a bus's effects with one instance per effect of chain that implements StatefulBusEffect. Other effects, which include every built-in one, keep no state between blocks and are skipped.
func (m *SoftwareMixer) SetBusEffects(bus string, chain EffectChain) {
	inst := make([]EffectInstance, 0, len(chain))
	for _, fx := range chain {
		if f, ok := fx.(StatefulBusEffect); ok && f != nil {
			inst = append(inst, f.Instance(m.sampleRate, m.channels))
		}
	}
	m.buses[bus] = inst
}

// Mix adds samples into dst after processing src through a bus. Buffers are interleaved float32. It does nothing when dst is shorter than src or src does not hold whole frames.
func (m *SoftwareMixer) Mix(dst, src []float32, bus string) {
	if len(dst) < len(src) {
		return
	}
	if len(src)%m.channels != 0 {
		return
	}
	m.scratch = append(m.scratch[:0], src...)
	for _, fx := range m.buses[bus] {
		if fx != nil {
			fx.Process(m.scratch)
		}
	}
	for i, v := range m.scratch {
		dst[i] += v
	}
}

// SampleRate returns the sample rate in hertz the mixer's effect instances were created for.
func (m *SoftwareMixer) SampleRate() int { return m.sampleRate }

// Channels returns the number of interleaved channels the mixer writes.
func (m *SoftwareMixer) Channels() int { return m.channels }
