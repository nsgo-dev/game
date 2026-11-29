package netplay

import (
	"encoding/binary"
	"errors"
	"slices"
	"time"
)

// CongestionConfig bounds a deterministic byte-rate controller. Rates are in bytes per second; MTU is the largest datagram Poll returns, framing included. A zero field takes its value from DefaultCongestionConfig.
type CongestionConfig struct {
	RateMin     int64
	RateMax     int64
	InitialRate int64
	MTU         int
}

// DefaultCongestionConfig starts at 256 KiB/s (about 2 Mbit/s), stays between 32 KiB/s and 8 MiB/s, and returns datagrams of at most 1200 bytes.
var DefaultCongestionConfig = CongestionConfig{RateMin: 32 << 10, RateMax: 8 << 20, InitialRate: 256 << 10, MTU: 1200}

// AckHeader carries the next reliable sequence the receiver is missing and a selective mask of later arrivals: bit i set means sequence Next+1+i arrived.
type AckHeader struct {
	Next uint32
	Mask uint64
}

// AckHeaderSize is the encoded size of an AckHeader: a 4-byte Next and an 8-byte Mask, both big-endian.
const AckHeaderSize = 12

// DatagramFrameOverhead is the length prefix Poll writes before each message in a datagram.
const DatagramFrameOverhead = 2

// maxPacerMTU is the largest MTU whose messages a 2-byte length prefix can describe.
const maxPacerMTU = DatagramFrameOverhead + 0xFFFF

var (
	errNilPacer          = errors.New("net: nil pacer")
	errEmptyPacerPayload = errors.New("net: empty payload")
	// ErrMalformedDatagram is returned by SplitDatagram for a datagram whose length prefixes do not describe its bytes exactly.
	ErrMalformedDatagram = errors.New("net: malformed paced datagram")
)

// Encode writes h into the first AckHeaderSize bytes of dst and reports whether dst was long enough.
func (h AckHeader) Encode(dst []byte) bool {
	if len(dst) < AckHeaderSize {
		return false
	}
	binary.BigEndian.PutUint32(dst[:4], h.Next)
	binary.BigEndian.PutUint64(dst[4:12], h.Mask)
	return true
}

// DecodeAckHeader reads an AckHeader from the first AckHeaderSize bytes of src and reports whether src was long enough.
func DecodeAckHeader(src []byte) (AckHeader, bool) {
	if len(src) < AckHeaderSize {
		return AckHeader{}, false
	}
	return AckHeader{Next: binary.BigEndian.Uint32(src[:4]), Mask: binary.BigEndian.Uint64(src[4:12])}, true
}

// AckTracker tracks received reliable sequence numbers, starting at 0, and produces a compact piggyback header. Sequences do not wrap: a transport using it must end the session before sequence 2^32. Arrivals more than 64 past Next are not recorded; the sender retransmits them.
type AckTracker struct {
	next uint32
	mask uint64
}

// Receive records the arrival of seq. Duplicates and sequences before Next are ignored.
func (a *AckTracker) Receive(seq uint32) {
	if seq < a.next {
		return
	}
	d := seq - a.next
	if d == 0 {
		// Advance past seq, then past every contiguous arrival the mask already holds; each step moves bit 0 (Next+1) into Next.
		a.next++
		for {
			arrived := a.mask&1 != 0
			a.mask >>= 1
			if !arrived {
				return
			}
			a.next++
		}
	}
	if d <= 64 {
		a.mask |= uint64(1) << (d - 1)
	}
}

// Header returns the acknowledgement state to piggyback on the next outgoing datagram.
func (a AckTracker) Header() AckHeader { return AckHeader{Next: a.next, Mask: a.mask} }

// Outbound is one application message awaiting pacing. A reliable message may share a datagram with the reliable messages queued after it, up to the MTU; an unreliable message always travels alone.
type Outbound struct {
	Payload  []byte
	Reliable bool
}

// Pacer spreads datagrams over time at an AIMD-controlled byte rate and coalesces queued reliable messages under the MTU. It reads no clock and starts no goroutine: the caller passes its own (fixed-step) time to Poll. It is not safe for concurrent use.
type Pacer struct {
	cfg         CongestionConfig
	rate        float64
	next        time.Time
	idle        bool
	queue       []Outbound
	queuedBytes int64
	lossStreak  int
}

// NewPacer returns a Pacer for cfg. Zero fields take DefaultCongestionConfig's values; RateMax is raised to RateMin, InitialRate is clamped into [RateMin, RateMax], and MTU is clamped to what a 2-byte length prefix can frame.
func NewPacer(cfg CongestionConfig) *Pacer {
	d := DefaultCongestionConfig
	if cfg.RateMin > 0 {
		d.RateMin = cfg.RateMin
	}
	if cfg.RateMax > 0 {
		d.RateMax = cfg.RateMax
	}
	if cfg.InitialRate > 0 {
		d.InitialRate = cfg.InitialRate
	}
	if cfg.MTU > 0 {
		d.MTU = cfg.MTU
	}
	if d.RateMax < d.RateMin {
		d.RateMax = d.RateMin
	}
	d.InitialRate = min(max(d.InitialRate, d.RateMin), d.RateMax)
	d.MTU = min(max(d.MTU, DatagramFrameOverhead+1), maxPacerMTU)
	return &Pacer{cfg: d, rate: float64(d.InitialRate), idle: true}
}

// Rate returns the current send rate in bytes per second.
func (p *Pacer) Rate() int64 {
	if p == nil {
		return 0
	}
	return int64(p.rate)
}

// QueueBytes returns the payload bytes waiting to be sent, framing excluded.
func (p *Pacer) QueueBytes() int64 {
	if p == nil {
		return 0
	}
	return p.queuedBytes
}

// DrainTime returns how long the queued bytes take to leave at the current rate.
func (p *Pacer) DrainTime() time.Duration {
	if p == nil || p.queuedBytes <= 0 {
		return 0
	}
	return time.Duration(float64(time.Second) * float64(p.queuedBytes) / p.rate)
}

// Enqueue copies msg into the queue. It returns ErrPayloadTooLarge for a payload that does not fit one datagram with its length prefix.
func (p *Pacer) Enqueue(msg Outbound) error {
	if p == nil {
		return errNilPacer
	}
	if len(msg.Payload) == 0 {
		return errEmptyPacerPayload
	}
	if len(msg.Payload)+DatagramFrameOverhead > p.cfg.MTU {
		return ErrPayloadTooLarge
	}
	msg.Payload = slices.Clone(msg.Payload)
	p.queue = append(p.queue, msg)
	p.queuedBytes += int64(len(msg.Payload))
	return nil
}

// Poll returns the datagrams whose pacing deadlines have elapsed at now. Each datagram holds one or more messages, each prefixed with its length as a big-endian uint16; SplitDatagram reverses it. A pacer whose queue ran empty does not bank the idle time as a burst: its next datagram is due at the first Poll after new messages arrive.
func (p *Pacer) Poll(now time.Time) [][]byte {
	if p == nil || len(p.queue) == 0 {
		return nil
	}
	if p.idle {
		p.idle = false
		if p.next.Before(now) {
			p.next = now
		}
	}
	var out [][]byte
	for len(p.queue) > 0 && !now.Before(p.next) {
		first := p.queue[0]
		wire := DatagramFrameOverhead + len(first.Payload)
		n := 1
		if first.Reliable {
			for n < len(p.queue) && p.queue[n].Reliable && wire+DatagramFrameOverhead+len(p.queue[n].Payload) <= p.cfg.MTU {
				wire += DatagramFrameOverhead + len(p.queue[n].Payload)
				n++
			}
		}
		packet := make([]byte, 0, wire)
		for _, m := range p.queue[:n] {
			packet = binary.BigEndian.AppendUint16(packet, uint16(len(m.Payload)))
			packet = append(packet, m.Payload...)
			p.queuedBytes -= int64(len(m.Payload))
		}
		out = append(out, packet)
		clear(p.queue[:n])
		p.queue = p.queue[n:]
		p.next = p.next.Add(time.Duration(float64(time.Second) * float64(wire) / p.rate))
	}
	if len(p.queue) == 0 {
		p.queue = nil
		p.idle = true
	}
	return out
}

// SplitDatagram returns the messages of a datagram Poll produced, as subslices of datagram. It returns ErrMalformedDatagram for an empty datagram, an empty message, or a length prefix that runs past the end.
func SplitDatagram(datagram []byte) ([][]byte, error) {
	if len(datagram) == 0 {
		return nil, ErrMalformedDatagram
	}
	var msgs [][]byte
	for len(datagram) > 0 {
		if len(datagram) < DatagramFrameOverhead {
			return nil, ErrMalformedDatagram
		}
		n := int(binary.BigEndian.Uint16(datagram))
		datagram = datagram[DatagramFrameOverhead:]
		if n == 0 || n > len(datagram) {
			return nil, ErrMalformedDatagram
		}
		msgs = append(msgs, datagram[:n:n])
		datagram = datagram[n:]
	}
	return msgs, nil
}

// Acked applies additive increase of one eighth of the newly acknowledged bytes, bounded by RateMax, and ends a loss streak.
func (p *Pacer) Acked(bytes int64) {
	if p == nil || bytes <= 0 {
		return
	}
	p.lossStreak = 0
	p.rate = min(p.rate+float64(bytes)*0.125, float64(p.cfg.RateMax))
}

// Lost applies multiplicative decrease to 70% of the current rate, bounded by RateMin.
func (p *Pacer) Lost() {
	if p == nil {
		return
	}
	p.lossStreak++
	p.rate = max(p.rate*0.7, float64(p.cfg.RateMin))
}

// LossStreak returns how many Lost calls happened since the last Acked.
func (p *Pacer) LossStreak() int {
	if p == nil {
		return 0
	}
	return p.lossStreak
}

// SetRate sets the current rate, clamped into [RateMin, RateMax]. A non-positive rate is ignored.
func (p *Pacer) SetRate(rate int64) {
	if p == nil || rate <= 0 {
		return
	}
	p.rate = float64(min(max(rate, p.cfg.RateMin), p.cfg.RateMax))
}
