package netplay

import (
	"math"
	"slices"
	"time"
)

const (
	// reliableWindow is how many reliable segments may be in flight on one stream, and how far ahead of recvNext a receiver buffers.
	reliableWindow = 1024

	reliableInitialRTO = 200 * time.Millisecond
	reliableMinRTO     = 20 * time.Millisecond
	reliableMaxRTO     = 2 * time.Second

	// reliableMaxBuffered is the default byte cap on out-of-order reliable payloads held ahead of a missing segment on one stream.
	reliableMaxBuffered = 4 << 20

	// reliableMaxRetransmits bounds the retransmissions one pump sends on a stream, so a long outage does not turn into a burst.
	reliableMaxRetransmits = 64

	// fastRetransmitThreshold is the number of later selectively acknowledged segments that triggers immediate fast retransmission of an earlier gap.
	fastRetransmitThreshold = 3
)

type reliableSegment struct {
	seq           uint32
	payload       []byte
	flags         byte
	wireBytes     int
	sentAt        time.Time
	due           time.Time
	retries       int
	sacked        bool
	fastDue       bool
	fastRetxFence uint32
}

type reliableOOOEntry struct {
	payload []byte
	flags   byte
}

// reliableStream implements end-to-end reliable, ordered delivery over an unreliable datagram link with a 1024-segment window, cumulative plus 64-bit selective acknowledgements, fast retransmit after three later SACKs, bounded out-of-order buffering, and RFC 6298 SRTT/RTTVAR/RTO estimation with Karn's rule. It is shared by RelayTransport, UDPServer, and UDPClient.
type reliableStream struct {
	// Sending side.
	sendSeq uint32
	unacked []*reliableSegment // in seq order

	// RFC 6298 RTT/RTO estimator.
	sampled  bool
	srtt     time.Duration
	rttvar   time.Duration
	rto      time.Duration
	minRTO   time.Duration
	ackSlack time.Duration

	// Receiving side.
	recvNext    uint32
	ooo         map[uint32]reliableOOOEntry
	oooBytes    int
	maxBuf      int
	ackDue      bool
	ackDueAt    time.Time
	unackedRecv int
}

func (s *reliableStream) init(maxBuf int) {
	s.initWithRTO(maxBuf, reliableMinRTO, 0)
}

func (s *reliableStream) initWithRTO(maxBuf int, minRTO, ackSlack time.Duration) {
	if maxBuf <= 0 {
		maxBuf = reliableMaxBuffered
	}
	if minRTO <= 0 {
		minRTO = reliableMinRTO
	}
	s.rto = reliableInitialRTO
	s.minRTO = minRTO
	s.ackSlack = ackSlack
	s.recvNext = 1
	s.ooo = make(map[uint32]reliableOOOEntry)
	s.maxBuf = maxBuf
}

func (s *reliableStream) canSend(segments int) bool {
	return len(s.unacked)+segments <= reliableWindow
}

// enqueue allocates the next reliable sequence number, builds its segment body via build(seq), records it in unacked with its initial retransmission deadline, and returns the segment.
func (s *reliableStream) enqueue(now time.Time, build func(seq uint32) []byte) *reliableSegment {
	return s.enqueueFlags(now, 0, build)
}

// enqueueFlags is enqueue storing caller-defined wire flags (such as wireFlagCompressed) on the segment so retransmissions preserve them.
func (s *reliableStream) enqueueFlags(now time.Time, flags byte, build func(seq uint32) []byte) *reliableSegment {
	s.sendSeq++
	rto := s.rto
	if rto <= 0 {
		rto = reliableInitialRTO
	}
	seg := &reliableSegment{
		seq:           s.sendSeq,
		payload:       build(s.sendSeq),
		flags:         flags,
		sentAt:        now,
		due:           now.Add(rto),
		fastRetxFence: s.sendSeq,
	}
	seg.wireBytes = len(seg.payload)
	s.unacked = append(s.unacked, seg)
	return seg
}

// receive processes an incoming reliable segment. If seq matches recvNext, deliver is called with fromOOO=false; returning false leaves recvNext unadvanced (backpressure) so the sender retransmits once room opens up. Out-of-order segments within the window are buffered up to maxBuf bytes (or s.maxBuf when maxBuf <= 0).
func (s *reliableStream) receive(seq uint32, payload []byte, maxBuf int, deliver func(seq uint32, payload []byte, fromOOO bool) bool) {
	s.receiveFlags(seq, payload, 0, maxBuf, func(seq uint32, payload []byte, _ byte, fromOOO bool) bool {
		return deliver(seq, payload, fromOOO)
	})
}

// receiveFlags is receive carrying per-segment wire flags (such as wireFlagCompressed) through out-of-order buffering into delivery.
func (s *reliableStream) receiveFlags(seq uint32, payload []byte, flags byte, maxBuf int, deliver func(seq uint32, payload []byte, flags byte, fromOOO bool) bool) {
	s.receiveFlagsAt(seq, payload, flags, maxBuf, time.Time{}, deliver)
}

// receiveFlagsAt is receiveFlags recording now when an acknowledgement becomes due for delayed-ack pacing.
func (s *reliableStream) receiveFlagsAt(seq uint32, payload []byte, flags byte, maxBuf int, now time.Time, deliver func(seq uint32, payload []byte, flags byte, fromOOO bool) bool) {
	if seq == 0 {
		return
	}
	s.markAckDue(now)
	if maxBuf <= 0 {
		maxBuf = s.maxBuf
		if maxBuf <= 0 {
			maxBuf = reliableMaxBuffered
		}
	}
	switch {
	case seq < s.recvNext || seq-s.recvNext >= reliableWindow:
		return // a duplicate, or too far ahead; the ack tells the sender where we are
	case seq > s.recvNext:
		if _, dup := s.ooo[seq]; !dup && s.oooBytes+len(payload) <= maxBuf {
			if s.ooo == nil {
				s.ooo = make(map[uint32]reliableOOOEntry)
			}
			s.ooo[seq] = reliableOOOEntry{payload: slices.Clone(payload), flags: flags}
			s.oooBytes += len(payload)
		}
		return
	}
	if !deliver(seq, payload, flags, false) {
		return
	}
	s.recvNext++
	s.drainBufferedFlagsAt(now, deliver)
}

func (s *reliableStream) markAckDue(now time.Time) {
	if !s.ackDue {
		s.ackDue = true
		s.ackDueAt = now
	}
	s.unackedRecv++
}

// drainBuffered delivers buffered out-of-order segments that follow recvNext while deliver accepts them.
func (s *reliableStream) drainBuffered(deliver func(seq uint32, payload []byte, fromOOO bool) bool) {
	s.drainBufferedFlags(func(seq uint32, payload []byte, _ byte, fromOOO bool) bool {
		return deliver(seq, payload, fromOOO)
	})
}

// drainBufferedFlags delivers buffered out-of-order segments with their stored wire flags while deliver accepts them.
func (s *reliableStream) drainBufferedFlags(deliver func(seq uint32, payload []byte, flags byte, fromOOO bool) bool) {
	s.drainBufferedFlagsAt(time.Time{}, deliver)
}

func (s *reliableStream) drainBufferedFlagsAt(now time.Time, deliver func(seq uint32, payload []byte, flags byte, fromOOO bool) bool) {
	for {
		next, ok := s.ooo[s.recvNext]
		if !ok {
			return
		}
		if !deliver(s.recvNext, next.payload, next.flags, true) {
			return
		}
		delete(s.ooo, s.recvNext)
		s.oooBytes -= len(next.payload)
		s.recvNext++
		s.markAckDue(now)
	}
}

// sackMask reports which of the 64 segments after recvNext have been buffered.
func (s *reliableStream) sackMask() uint64 {
	var mask uint64
	for seq := range s.ooo {
		if d := seq - s.recvNext - 1; d < 64 {
			mask |= 1 << d
		}
	}
	return mask
}

// takeAck clears ackDue and returns the current cumulative ack and 64-bit SACK mask if an acknowledgement is due.
func (s *reliableStream) takeAck() (next uint32, mask uint64, ok bool) {
	if !s.ackDue {
		return 0, 0, false
	}
	s.ackDue = false
	s.ackDueAt = time.Time{}
	s.unackedRecv = 0
	return s.recvNext, s.sackMask(), true
}

// piggybackAck returns the current cumulative ack and 64-bit SACK mask whenever this stream has received at least one segment (or has buffered OOO segments), clearing ackDue so no redundant standalone ack is sent.
func (s *reliableStream) piggybackAck() (next uint32, mask uint64, ok bool) {
	if !s.ackDue && s.recvNext <= 1 && len(s.ooo) == 0 {
		return 0, 0, false
	}
	s.ackDue = false
	s.ackDueAt = time.Time{}
	s.unackedRecv = 0
	return s.recvNext, s.sackMask(), true
}

// shouldSendIdleAck reports whether a standalone acknowledgement should be flushed now because ackDelay has elapsed, an out-of-order gap needs SACK feedback, or at least maxUnackedRecv segments arrived since the last acknowledgement.
func (s *reliableStream) shouldSendIdleAck(now time.Time, ackDelay time.Duration, maxUnackedRecv int) bool {
	if !s.ackDue {
		return false
	}
	if len(s.ooo) > 0 {
		return true
	}
	if maxUnackedRecv > 0 && s.unackedRecv >= maxUnackedRecv {
		return true
	}
	if ackDelay <= 0 || s.ackDueAt.IsZero() {
		return true
	}
	return !now.Before(s.ackDueAt.Add(ackDelay))
}

type ackResult struct {
	firstAcked      int
	ackedBytes      int64
	highestAcked    uint32
	lastRTT         time.Duration
	hasRTT          bool
	fastRetransmits int
	lostSeq         uint32
}

// ack drops acknowledged segments, marks selectively acknowledged ones and updates the retransmission timeout from segments sent once (Karn's rule). A segment is timed when it is first acknowledged, cumulatively or selectively, so a segment held back behind a lost one does not count the wait for that one's retransmission.
func (s *reliableStream) ack(next uint32, mask uint64, now time.Time) ackResult {
	return s.ackInternal(next, mask, now, false)
}

// ackMonotonic is ack for links whose acknowledgements are guaranteed to be processed in strictly increasing send order (such as AEAD-sequenced UDP ACKs). Because stale reordered ACKs have already been discarded, a cleared SACK bit (or a segment equal to next) safely clears seg.sacked if the receiver evicted an out-of-order segment under reassembly memory pressure.
func (s *reliableStream) ackMonotonic(next uint32, mask uint64, now time.Time) ackResult {
	return s.ackInternal(next, mask, now, true)
}

func (s *reliableStream) ackInternal(next uint32, mask uint64, now time.Time, allowRenege bool) ackResult {
	var res ackResult
	if next == 0 || (s.sendSeq < math.MaxUint32 && next > s.sendSeq+1) {
		return res // acknowledges messages never sent
	}
	keep := s.unacked[:0]
	for _, seg := range s.unacked {
		if seg.seq < next {
			if !seg.sacked {
				wb := max(seg.wireBytes, len(seg.payload))
				res.ackedBytes += int64(wb)
				if seg.seq > res.highestAcked {
					res.highestAcked = seg.seq
				}
				if seg.retries == 0 {
					rtt := now.Sub(seg.sentAt)
					s.sample(rtt)
					res.firstAcked++
					if rtt >= 0 {
						res.lastRTT = rtt
						res.hasRTT = true
					}
				}
			}
			continue
		}
		if seg.seq == next {
			if allowRenege && seg.sacked {
				seg.sacked = false
			}
		} else if d := seg.seq - next - 1; d < 64 {
			if mask&(1<<d) != 0 {
				if !seg.sacked {
					seg.sacked = true
					seg.fastDue = false
					wb := max(seg.wireBytes, len(seg.payload))
					res.ackedBytes += int64(wb)
					if seg.seq > res.highestAcked {
						res.highestAcked = seg.seq
					}
					if seg.retries == 0 {
						rtt := now.Sub(seg.sentAt)
						s.sample(rtt)
						res.firstAcked++
						if rtt >= 0 {
							res.lastRTT = rtt
							res.hasRTT = true
						}
					}
				}
			} else if allowRenege && seg.sacked {
				seg.sacked = false
			}
		}
		keep = append(keep, seg)
	}
	clear(s.unacked[len(keep):])
	s.unacked = keep

	// Trigger fast retransmit for any unsacked segment with at least fastRetransmitThreshold later SACKed segments past its fastRetxFence.
	if mask != 0 && len(s.unacked) > fastRetransmitThreshold {
		sackedCount := 0
		for i := len(s.unacked) - 1; i >= 0; i-- {
			seg := s.unacked[i]
			if seg.sacked {
				sackedCount++
				continue
			}
			if seg.fastDue || sackedCount < fastRetransmitThreshold {
				continue
			}
			later := sackedCount
			if seg.fastRetxFence > seg.seq {
				later = 0
				for j := i + 1; j < len(s.unacked); j++ {
					if s.unacked[j].sacked && s.unacked[j].seq > seg.fastRetxFence {
						later++
						if later >= fastRetransmitThreshold {
							break
						}
					}
				}
			}
			if later >= fastRetransmitThreshold {
				seg.fastDue = true
				res.fastRetransmits++
				if res.lostSeq == 0 || seg.seq < res.lostSeq {
					res.lostSeq = seg.seq
				}
			}
		}
	}
	return res
}

// hasEvictableOOO reports whether the stream holds at least one out-of-order segment strictly ahead of recvNext.
func (s *reliableStream) hasEvictableOOO() bool {
	for seq := range s.ooo {
		if seq > s.recvNext {
			return true
		}
	}
	return false
}

// evictHighestOOO drops the furthest-ahead out-of-order segment strictly greater than recvNext to free reassembly budget for in-order delivery, marking an acknowledgement due so the sender learns of the updated SACK mask.
func (s *reliableStream) evictHighestOOO() (freed int, ok bool) {
	var bestSeq uint32
	for seq := range s.ooo {
		if seq <= s.recvNext {
			continue
		}
		if !ok || seq > bestSeq {
			bestSeq = seq
			ok = true
		}
	}
	if !ok {
		return 0, false
	}
	freed = len(s.ooo[bestSeq].payload)
	delete(s.ooo, bestSeq)
	s.oooBytes -= freed
	s.ackDue = true
	return freed, true
}

// sample folds a round-trip time into the retransmission timeout as RFC 6298 does.
func (s *reliableStream) sample(rtt time.Duration) {
	if rtt < 0 {
		return
	}
	if !s.sampled {
		s.sampled = true
		s.srtt, s.rttvar = rtt, rtt/2
	} else {
		diff := s.srtt - rtt
		if diff < 0 {
			diff = -diff
		}
		s.rttvar = (3*s.rttvar + diff) / 4
		s.srtt = (7*s.srtt + rtt) / 8
	}
	minRTO := s.minRTO
	if minRTO <= 0 {
		minRTO = reliableMinRTO
	}
	varPart := 4 * s.rttvar
	if s.ackSlack > varPart {
		varPart = s.ackSlack
	}
	s.rto = min(max(s.srtt+varPart, minRTO), reliableMaxRTO)
}

// forEachRetransmit invokes send for up to maxCount unacknowledged, unsacked segments that are either marked for fast retransmit or whose retransmission deadline has elapsed at now. If send returns false (for example, sequence space exhausted), iteration stops immediately without advancing that segment's timer.
func (s *reliableStream) forEachRetransmit(now time.Time, maxCount int, send func(seg *reliableSegment) bool) {
	s.forEachRetransmitKind(now, maxCount, func(seg *reliableSegment, _ bool) bool {
		return send(seg)
	})
}

func (s *reliableStream) forEachRetransmitKind(now time.Time, maxCount int, send func(seg *reliableSegment, isRTO bool) bool) {
	if maxCount <= 0 {
		maxCount = reliableMaxRetransmits
	}
	rto := s.rto
	if rto <= 0 {
		rto = reliableInitialRTO
	}
	sent := 0
	for _, seg := range s.unacked {
		if sent == maxCount {
			return
		}
		if seg.sacked || (!seg.fastDue && now.Before(seg.due)) {
			continue
		}
		isRTO := !seg.fastDue
		if !send(seg, isRTO) {
			return
		}
		seg.fastDue = false
		seg.fastRetxFence = s.sendSeq
		seg.retries++
		seg.sentAt = now
		seg.due = now.Add(min(rto<<min(seg.retries, 6), reliableMaxRTO))
		sent++
	}
}
