package sound

import "slices"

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
		taps:       map[string][]float32{},
		knownOrder: map[string]struct{}{},
	}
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
