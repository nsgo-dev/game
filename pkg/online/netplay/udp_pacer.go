package netplay

import (
	"encoding/binary"
	"math"
	"slices"
	"time"
)

const (
	udpMinRTO               = 70 * time.Millisecond
	udpAckSlack             = 40 * time.Millisecond
	udpAckDelay             = 25 * time.Millisecond
	udpAckEveryN            = 8
	udpPackedHeaderOverhead = 2  // ack_count(1) + item_count(1)
	udpPackedAckSize        = 13 // channel(1) + next(4) + mask(8)
	udpPackedItemHeader     = 4  // type(1) + channel(1) + len(2)
	maxPackedCount          = 255
)

type udpPackedAck struct {
	ch   Channel
	next uint32
	mask uint64
}

type udpPackedItem struct {
	typ   byte
	rawCh byte
	body  []byte
}

func encodeUDPPackedPayload(dst []byte, acks []udpPackedAck, items []udpPackedItem) []byte {
	dst = append(dst, byte(len(acks)))
	for _, a := range acks {
		dst = append(dst, byte(a.ch))
		dst = binary.BigEndian.AppendUint32(dst, a.next)
		dst = binary.BigEndian.AppendUint64(dst, a.mask)
	}
	dst = append(dst, byte(len(items)))
	for _, it := range items {
		dst = append(dst, it.typ, it.rawCh)
		dst = binary.BigEndian.AppendUint16(dst, uint16(len(it.body)))
		dst = append(dst, it.body...)
	}
	return dst
}

func decodeUDPPackedPayload(src []byte) (acks []udpPackedAck, items []udpPackedItem, ok bool) {
	off := 0
	if len(src)-off < 1 {
		return nil, nil, false
	}
	ackCount := int(src[off])
	off++
	if ackCount*udpPackedAckSize > len(src)-off {
		return nil, nil, false
	}
	if ackCount > 0 {
		acks = make([]udpPackedAck, ackCount)
		for i := range ackCount {
			acks[i] = udpPackedAck{
				ch:   Channel(src[off]),
				next: binary.BigEndian.Uint32(src[off+1 : off+5]),
				mask: binary.BigEndian.Uint64(src[off+5 : off+13]),
			}
			off += udpPackedAckSize
		}
	}
	if len(src)-off < 1 {
		return nil, nil, false
	}
	itemCount := int(src[off])
	off++
	if itemCount == 0 || itemCount*udpPackedItemHeader > len(src)-off {
		return nil, nil, false
	}
	if itemCount > 0 {
		items = make([]udpPackedItem, itemCount)
		for i := range itemCount {
			if len(src)-off < udpPackedItemHeader {
				return nil, nil, false
			}
			typ := src[off]
			rawCh := src[off+1]
			blen := int(binary.BigEndian.Uint16(src[off+2 : off+4]))
			off += udpPackedItemHeader
			if blen > len(src)-off {
				return nil, nil, false
			}
			items[i] = udpPackedItem{
				typ:   typ,
				rawCh: rawCh,
				body:  src[off : off+blen],
			}
			off += blen
		}
	}
	if off != len(src) {
		return nil, nil, false
	}
	return acks, items, true
}

type udpPendingUnrel struct {
	ch         Channel
	compressed bool
	payload    []byte
	fragIdx    uint16
	fragCount  uint16
	msgID      uint32
}

type udpPendingRel struct {
	fragIdx   uint16
	fragCount uint16
	flags     byte
	data      []byte
}

func udpMaxPackedReliableData(mtu int) int {
	overhead := udpSealedHeader + udpPackedHeaderOverhead + udpPackedAckSize + udpPackedItemHeader + udpReliableHeader
	return max(64, mtu-overhead)
}

func (st *udpPeerState) initPacer(congCfg CongestionConfig, chCfg ChannelConfig) {
	resolved := resolveCongestionConfig(congCfg, chCfg.mtu())
	st.paced = true
	st.rate.init(resolved)
	for _, ln := range st.lanes {
		ln.stream.minRTO = udpMinRTO
		ln.stream.ackSlack = udpAckSlack
	}
}

func (st *udpPeerState) reconfigurePacer(congCfg CongestionConfig, chCfg ChannelConfig) {
	resolved := resolveCongestionConfig(congCfg, chCfg.mtu())
	if !st.paced {
		st.initPacer(congCfg, chCfg)
		return
	}
	st.rate.reconfigure(resolved)
}

func (st *udpPeerState) pacedLane(ch Channel) *reliableLane {
	ln := st.lane(ch)
	if st.paced && ln.stream.minRTO < udpMinRTO {
		ln.stream.minRTO = udpMinRTO
		ln.stream.ackSlack = udpAckSlack
	}
	return ln
}

func (st *udpPeerState) queuedBytes() int64 {
	return st.unrelQueuedBytes + st.relQueuedBytes
}

func (st *udpPeerState) sendRate() int64 {
	if !st.paced {
		return 0
	}
	return st.rate.sendRate()
}

func (st *udpPeerState) drainTime() time.Duration {
	if !st.paced {
		return 0
	}
	return st.rate.drainTime(st.queuedBytes())
}

func (st *udpPeerState) unackedBytes() int64 {
	var total int64
	for _, ln := range st.lanes {
		for _, seg := range ln.stream.unacked {
			if !seg.sacked {
				total += int64(max(seg.wireBytes, len(seg.payload)))
			}
		}
	}
	return total
}

func (st *udpPeerState) hasDueRetransmit(now time.Time) bool {
	for _, ln := range st.lanes {
		for _, seg := range ln.stream.unacked {
			if !seg.sacked && (seg.fastDue || !now.Before(seg.due)) {
				return true
			}
		}
	}
	return false
}

func (st *udpPeerState) hasQueued(now time.Time) bool {
	if len(st.unrelPending) > 0 || st.hasDueRetransmit(now) {
		return true
	}
	return (st.relQueuedBytes > 0 || len(st.relOrder) > 0) && st.unackedBytes() < st.rate.inFlightLimit()
}

// enqueueSend queues an application message (already optionally compressed) into the peer's pacer queues.
func (st *udpPeerState) enqueueSend(ch Channel, wirePayload []byte, compressed bool, cfg ChannelConfig, sendSeq *uint32) error {
	if !cfg.allowsChannel(ch) {
		return ErrInvalidPacket
	}
	if len(wirePayload) > maxUDPPayloadSize {
		return ErrPayloadTooLarge
	}
	mtu := st.rate.cfg.MTU
	if mtu <= 0 {
		mtu = cfg.mtu()
	}
	if ch.isUnreliable() {
		budget := st.rate.unrelBudgetBytes()
		if st.unrelQueuedBytes > 0 && st.unrelQueuedBytes+int64(len(wirePayload)) > budget {
			if st.rate.cfg.UnreliablePolicy == UnreliableRefuse {
				return ErrCongestionBudget
			}
			return nil
		}
		if len(wirePayload) <= udpMaxUnfragmentedPayload(mtu) {
			if *sendSeq == math.MaxUint32 {
				return ErrSequenceExhausted
			}
			st.unrelPending = append(st.unrelPending, udpPendingUnrel{
				ch:         ch,
				compressed: compressed,
				payload:    slices.Clone(wirePayload),
				fragCount:  1,
			})
			st.unrelQueuedBytes += int64(len(wirePayload))
			return nil
		}
		maxFrag := udpMaxFragmentData(mtu)
		count := (len(wirePayload) + maxFrag - 1) / maxFrag
		if count > maxUDPFragments {
			return ErrPayloadTooLarge
		}
		if uint64(*sendSeq)+uint64(count) > math.MaxUint32 {
			return ErrSequenceExhausted
		}
		for i := range count {
			start := i * maxFrag
			end := min(start+maxFrag, len(wirePayload))
			st.unrelPending = append(st.unrelPending, udpPendingUnrel{
				ch:         ch,
				compressed: compressed,
				payload:    slices.Clone(wirePayload[start:end]),
				fragIdx:    uint16(i),
				fragCount:  uint16(count),
			})
			st.unrelQueuedBytes += int64(end - start)
		}
		return nil
	}

	// Reliable ordered channel or extra reliable lane.
	maxSeg := udpMaxPackedReliableData(mtu)
	count := 1
	if len(wirePayload) > maxSeg {
		count = (len(wirePayload) + maxSeg - 1) / maxSeg
	}
	if count > maxUDPFragments {
		return ErrPayloadTooLarge
	}
	ln := st.pacedLane(ch)
	if len(ln.stream.unacked)+len(ln.pending)+count > reliableWindow {
		return ErrReliableBacklog
	}
	if uint64(*sendSeq)+uint64(count) > math.MaxUint32 {
		return ErrSequenceExhausted
	}
	var flags byte
	if compressed {
		flags = wireFlagCompressed
	}
	wasEmpty := len(ln.pending) == 0
	for i := range count {
		var chunk []byte
		if len(wirePayload) > 0 {
			start := i * maxSeg
			end := min(start+maxSeg, len(wirePayload))
			chunk = slices.Clone(wirePayload[start:end])
		}
		ln.pending = append(ln.pending, udpPendingRel{
			fragIdx:   uint16(i),
			fragCount: uint16(count),
			flags:     flags,
			data:      chunk,
		})
		st.relQueuedBytes += int64(len(chunk))
	}
	if wasEmpty {
		st.relOrder = append(st.relOrder, ch)
	}
	return nil
}

func (st *udpPeerState) peekPiggybackAcks(maxAcks int) []udpPackedAck {
	if len(st.lanes) == 0 || maxAcks <= 0 {
		return nil
	}
	var chs []Channel
	for ch, ln := range st.lanes {
		if ln.stream.ackDue || ln.stream.recvNext > 1 || len(ln.stream.ooo) > 0 {
			chs = append(chs, ch)
		}
	}
	if len(chs) == 0 {
		return nil
	}
	// Prioritize lanes with ackDue == true, then deterministic channel order.
	slices.SortFunc(chs, func(a, b Channel) int {
		da := st.lanes[a].stream.ackDue
		db := st.lanes[b].stream.ackDue
		if da != db {
			if da {
				return -1
			}
			return 1
		}
		if a < b {
			return -1
		}
		if a > b {
			return 1
		}
		return 0
	})
	if len(chs) > maxAcks {
		chs = chs[:maxAcks]
	}
	acks := make([]udpPackedAck, 0, len(chs))
	for _, ch := range chs {
		ln := st.lanes[ch]
		acks = append(acks, udpPackedAck{ch: ch, next: ln.stream.recvNext, mask: ln.stream.sackMask()})
	}
	return acks
}

func (st *udpPeerState) commitPiggybackAcks(acks []udpPackedAck) {
	for _, a := range acks {
		if ln := st.lanes[a.ch]; ln != nil {
			ln.stream.ackDue = false
			ln.stream.ackDueAt = time.Time{}
			ln.stream.unackedRecv = 0
		}
	}
}

func (st *udpPeerState) sortedLanes() []Channel {
	if len(st.lanes) == 0 {
		return nil
	}
	chs := make([]Channel, 0, len(st.lanes))
	for ch := range st.lanes {
		chs = append(chs, ch)
	}
	slices.Sort(chs)
	return chs
}

// pollSend drains paced datagrams whose deadlines have arrived at now, coalescing small reliable messages and retransmissions up to MTU and piggybacking pending ACKs.
func (st *udpPeerState) pollSend(
	now time.Time,
	dir uint32,
	peer PeerID,
	dataTyp, relTyp, fragTyp, packedTyp byte,
	sendSeq *uint32,
	cipher *udpCipher,
) [][]byte {
	if !st.paced || !st.rate.beginPoll(now, st.hasQueued(now)) {
		return nil
	}
	mtu := st.rate.cfg.MTU
	var out [][]byte
	unrelBurst := 0
	retxLeft := reliableMaxRetransmits

	for st.rate.canSendMore(now) {
		hasRelWork := (retxLeft > 0 && st.hasDueRetransmit(now)) || len(st.relOrder) > 0
		if len(st.unrelPending) > 0 && (unrelBurst < 2 || !hasRelWork) {
			u := st.unrelPending[0]
			st.unrelPending[0] = udpPendingUnrel{}
			st.unrelPending = st.unrelPending[1:]
			if len(st.unrelPending) == 0 {
				st.unrelPending = nil
			}
			st.unrelQueuedBytes -= int64(len(u.payload))
			if st.unrelQueuedBytes < 0 {
				st.unrelQueuedBytes = 0
			}

			seq, ok := nextSeq(sendSeq)
			if !ok {
				break
			}
			var rawCh = byte(u.ch)
			if u.compressed {
				rawCh |= wireFlagCompressed
			}
			var itemTyp byte
			var itemBody []byte
			if u.fragCount == 1 {
				itemTyp = dataTyp
				itemBody = u.payload
			} else {
				if u.fragIdx == 0 {
					u.msgID = seq
					// Propagate msgID to remaining fragments of the same message.
					for i := range st.unrelPending {
						if st.unrelPending[i].fragCount == u.fragCount && st.unrelPending[i].fragIdx == uint16(i+1) && st.unrelPending[i].msgID == 0 {
							st.unrelPending[i].msgID = seq
						} else {
							break
						}
					}
				}
				itemTyp = fragTyp
				itemBody = encodeUDPFragmentPayload(u.msgID, u.fragIdx, u.fragCount, u.payload)
			}

			// Piggyback acks if they fit inside MTU along with this unreliable item.
			maxAckRoom := mtu - udpSealedHeader - udpPackedHeaderOverhead - udpPackedItemHeader - len(itemBody)
			var acks []udpPackedAck
			if maxAckRoom >= udpPackedAckSize {
				acks = st.peekPiggybackAcks(min(maxPackedCount, maxAckRoom/udpPackedAckSize))
			}
			var dg []byte
			if len(acks) > 0 {
				st.commitPiggybackAcks(acks)
				packed := encodeUDPPackedPayload(nil, acks, []udpPackedItem{{typ: itemTyp, rawCh: rawCh, body: itemBody}})
				dg = cipher.sealRaw(nil, dir, packedTyp, peer, seq, byte(ChannelReliableOrdered), packed)
			} else {
				dg = cipher.sealRaw(nil, dir, itemTyp, peer, seq, rawCh, itemBody)
			}
			st.rate.onPacketSent(len(dg))
			out = append(out, dg)
			unrelBurst++
			continue
		}

		unrelBurst = 0
		if !hasRelWork {
			break
		}

		// Pack retransmissions and new reliable segments up to MTU, with piggybacked acks.
		acks := st.peekPiggybackAcks(4)
		var items []udpPackedItem
		itemsBytes := 0
		fitsPacked := func(bodyLen int) bool {
			if len(items) >= maxPackedCount {
				return false
			}
			if len(items) == 0 {
				// Trim extra acks if needed so the first reliable item always fits; drop all acks only if MTU cannot fit even one ack alongside it.
				// When all acks are trimmed, still allow the first queued item to leave as a standalone datagram so a runtime MTU reduction never stalls the stream.
				for len(acks) > 0 && udpSealedHeader+udpPackedHeaderOverhead+len(acks)*udpPackedAckSize+udpPackedItemHeader+bodyLen > mtu {
					acks = acks[:len(acks)-1]
				}
				return true
			}
			total := udpSealedHeader + udpPackedHeaderOverhead + len(acks)*udpPackedAckSize + itemsBytes + udpPackedItemHeader + bodyLen
			return total <= mtu
		}

		// 1. Due retransmissions (fast retransmits first, then RTO).
		if retxLeft > 0 {
			for _, ch := range st.sortedLanes() {
				ln := st.lanes[ch]
				rto := ln.stream.rto
				if rto <= 0 {
					rto = reliableInitialRTO
				}
				for _, seg := range ln.stream.unacked {
					if retxLeft == 0 || len(items) >= maxPackedCount {
						break
					}
					if seg.sacked || (!seg.fastDue && now.Before(seg.due)) {
						continue
					}
					if !fitsPacked(len(seg.payload)) {
						break
					}
					isRTO := !seg.fastDue
					st.rate.onLoss(now, ch, seg.seq, ln.stream.sendSeq, isRTO)
					seg.fastDue = false
					seg.fastRetxFence = ln.stream.sendSeq
					seg.retries++
					seg.sentAt = now
					seg.due = now.Add(min(rto<<min(seg.retries, 6), reliableMaxRTO))
					retxLeft--
					items = append(items, udpPackedItem{
						typ:   relTyp,
						rawCh: byte(ch) | seg.flags,
						body:  seg.payload,
					})
					itemsBytes += udpPackedItemHeader + len(seg.payload)
				}
			}
		}

		// 2. Coalesce queued reliable segments round-robin across active lanes (respecting BDP in-flight limit).
		inFlight := st.unackedBytes()
		inFlightCap := st.rate.inFlightLimit()
		for len(st.relOrder) > 0 && len(items) < maxPackedCount && inFlight < inFlightCap {
			progressed := false
			for idx := 0; idx < len(st.relOrder); {
				ch := st.relOrder[idx]
				ln := st.lanes[ch]
				if ln == nil || len(ln.pending) == 0 {
					st.relOrder = slices.Delete(st.relOrder, idx, idx+1)
					continue
				}
				p := ln.pending[0]
				bodyLen := udpReliableHeader + len(p.data)
				if !fitsPacked(bodyLen) {
					idx++
					continue
				}
				ln.pending[0] = udpPendingRel{}
				ln.pending = ln.pending[1:]
				st.relQueuedBytes -= int64(len(p.data))
				if st.relQueuedBytes < 0 {
					st.relQueuedBytes = 0
				}
				seg := ln.stream.enqueueFlags(now, p.flags, func(relSeq uint32) []byte {
					return encodeUDPReliablePayload(relSeq, p.fragIdx, p.fragCount, p.data)
				})
				seg.wireBytes = udpSealedHeader + udpPackedItemHeader + len(seg.payload)
				inFlight += int64(seg.wireBytes)
				items = append(items, udpPackedItem{
					typ:   relTyp,
					rawCh: byte(ch) | p.flags,
					body:  seg.payload,
				})
				itemsBytes += udpPackedItemHeader + len(seg.payload)
				progressed = true
				if len(ln.pending) == 0 {
					ln.pending = nil
					st.relOrder = slices.Delete(st.relOrder, idx, idx+1)
				} else {
					// Rotate to back for round-robin fairness across lanes.
					st.relOrder = append(slices.Delete(st.relOrder, idx, idx+1), ch)
				}
				break
			}
			if !progressed {
				break
			}
		}

		if len(items) == 0 {
			break
		}
		seq, ok := nextSeq(sendSeq)
		if !ok {
			break
		}
		var dg []byte
		if len(items) == 1 && len(acks) == 0 {
			dg = cipher.sealRaw(nil, dir, relTyp, peer, seq, items[0].rawCh, items[0].body)
		} else {
			st.commitPiggybackAcks(acks)
			packed := encodeUDPPackedPayload(nil, acks, items)
			dg = cipher.sealRaw(nil, dir, packedTyp, peer, seq, byte(ChannelReliableOrdered), packed)
		}
		st.rate.onPacketSent(len(dg))
		out = append(out, dg)
	}

	if !st.hasQueued(now) {
		st.rate.markIdle()
	}
	return out
}

// flushIdleAcks emits standalone ACKs for lanes whose ackDelay or unacked threshold has elapsed (or that have OOO gaps) after outgoing traffic has had a chance to piggyback.
func (st *udpPeerState) flushIdleAcks(
	now time.Time,
	dir uint32,
	peer PeerID,
	ackTyp byte,
	sendSeq *uint32,
	cipher *udpCipher,
) [][]byte {
	var out [][]byte
	for _, ch := range st.sortedLanes() {
		ln := st.lanes[ch]
		if !ln.stream.shouldSendIdleAck(now, udpAckDelay, udpAckEveryN) {
			continue
		}
		if next, mask, ok := ln.stream.takeAck(); ok {
			if seq, seqOK := nextSeq(sendSeq); seqOK {
				out = append(out, cipher.seal(nil, dir, ackTyp, peer, seq, ch, encodeUDPAckPayload(next, mask)))
			}
		}
	}
	return out
}

// handlePacked processes a decrypted UDPPackedPayload datagram, applying piggybacked ACKs first and then dispatching each sub-item.
func (st *udpPeerState) handlePacked(
	aeadSeq uint32,
	pt []byte,
	from PeerID,
	cfg ChannelConfig,
	now time.Time,
	maxInflated int,
	expectedDataTyp, expectedRelTyp, expectedFragTyp byte,
	onDecompRefused func(),
	canDeliver func() bool,
	deliver func(Packet) bool,
) (ackRTT time.Duration, hasAckRTT bool) {
	acks, items, ok := decodeUDPPackedPayload(pt)
	if !ok || len(items) == 0 {
		return 0, false
	}
	for _, it := range items {
		if it.typ != expectedDataTyp && it.typ != expectedFragTyp && it.typ != expectedRelTyp {
			return 0, false
		}
	}
	for _, a := range acks {
		if !cfg.allowsChannel(a.ch) || !a.ch.isReliable() {
			continue
		}
		if aeadSeq > 0 && aeadSeq <= st.lastAckSeq[a.ch] {
			continue
		}
		if aeadSeq > 0 {
			if st.lastAckSeq == nil {
				st.lastAckSeq = make(map[Channel]uint32)
			}
			st.lastAckSeq[a.ch] = aeadSeq
		}
		if ln := st.lanes[a.ch]; ln != nil {
			res := ln.stream.ackMonotonic(a.next, a.mask, now)
			if res.hasRTT {
				ackRTT = res.lastRTT
				hasAckRTT = true
				if st.paced {
					st.rate.onRTT(now, res.lastRTT)
				}
			}
			if res.ackedBytes > 0 && st.paced {
				st.rate.onAcked(now, a.ch, res.ackedBytes, res.highestAcked)
			}
		}
	}
	for _, it := range items {
		compressed := (it.rawCh & wireFlagCompressed) != 0
		ch := Channel(it.rawCh &^ wireFlagCompressed)
		switch it.typ {
		case expectedDataTyp:
			st.handleDataCompressed(ch, aeadSeq, it.body, compressed, from, cfg, maxInflated, onDecompRefused, func(p Packet) {
				_ = deliver(p)
			})
		case expectedFragTyp:
			st.handleFragmentCompressed(ch, it.body, compressed, from, cfg, now, maxInflated, onDecompRefused, func(p Packet) {
				_ = deliver(p)
			})
		case expectedRelTyp:
			st.handleReliableAt(ch, it.body, compressed, from, cfg, now, maxInflated, onDecompRefused, canDeliver, deliver)
		}
	}
	return ackRTT, hasAckRTT
}

// handleReliableAt processes an incoming reliable segment without immediately creating a standalone ACK datagram, recording now for delayed/piggybacked ACKs.
func (st *udpPeerState) handleReliableAt(
	ch Channel,
	pt []byte,
	compressed bool,
	from PeerID,
	cfg ChannelConfig,
	now time.Time,
	maxInflated int,
	onDecompRefused func(),
	canDeliver func() bool,
	deliver func(Packet) bool,
) {
	if !cfg.allowsChannel(ch) || !ch.isReliable() {
		return
	}
	relSeq, _, _, _, ok := decodeUDPReliablePayload(pt)
	if !ok {
		return
	}
	ln := st.pacedLane(ch)
	maxBytes := cfg.maxReassemblyBytes()
	streamCap := reliableMaxBuffered
	if maxBytes > 0 {
		other := st.reasm.reliableBytes + st.otherReliableOOOBytes(ch)
		if relSeq > ln.stream.recvNext && relSeq-ln.stream.recvNext < reliableWindow {
			if _, dup := ln.stream.ooo[relSeq]; !dup {
				st.reasm.evictFor(len(pt), other+ln.stream.oooBytes, maxBytes, fragKey{}, false)
			}
		}
		avail := maxBytes - other - st.reasm.totalBytes
		if avail < 0 {
			avail = 0
		}
		streamCap = min(reliableMaxBuffered, avail)
	}
	var flags byte
	if compressed {
		flags = wireFlagCompressed
	}
	ln.stream.receiveFlagsAt(relSeq, pt, flags, streamCap, now, func(_ uint32, segBody []byte, segFlags byte, fromOOO bool) bool {
		return st.deliverReliableSegment(ch, ln, from, segBody, segFlags, fromOOO, maxBytes, maxInflated, onDecompRefused, canDeliver, deliver)
	})
}

// pumpPaced drains buffered OOO segments, emits paced sends and retransmits, and flushes idle standalone ACKs.
func (st *udpPeerState) pumpPaced(
	from PeerID,
	cfg ChannelConfig,
	now time.Time,
	dir uint32,
	peer PeerID,
	dataTyp, relTyp, fragTyp, ackTyp, packedTyp byte,
	sendSeq *uint32,
	cipher *udpCipher,
	maxInflated int,
	onDecompRefused func(),
	canDeliver func() bool,
	deliver func(Packet) bool,
) [][]byte {
	st.reasm.pruneExpired(now)
	maxBytes := cfg.maxReassemblyBytes()
	for _, ch := range st.sortedLanes() {
		ln := st.lanes[ch]
		ln.stream.drainBufferedFlagsAt(now, func(_ uint32, segBody []byte, segFlags byte, fromOOO bool) bool {
			return st.deliverReliableSegment(ch, ln, from, segBody, segFlags, fromOOO, maxBytes, maxInflated, onDecompRefused, canDeliver, deliver)
		})
	}
	out := st.pollSend(now, dir, peer, dataTyp, relTyp, fragTyp, packedTyp, sendSeq, cipher)
	if acks := st.flushIdleAcks(now, dir, peer, ackTyp, sendSeq, cipher); len(acks) > 0 {
		out = append(out, acks...)
	}
	return out
}
