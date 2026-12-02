package netplay

import (
	"encoding/binary"
	"math"
	"slices"
	"time"
)

const (
	// udpReliableHeader is the 8-byte plaintext header inside udpReliable and udpServerReliable datagrams: rel_seq(4) | frag_index(2) | frag_count(2).
	udpReliableHeader = 8
	// udpAckPayloadSize is the 12-byte plaintext payload of udpAck and udpServerAck datagrams: next(4) | mask(8).
	udpAckPayloadSize = 12
	// udpFragmentHeader is the 8-byte plaintext header inside udpFragment and udpServerFragment datagrams: msg_id(4) | frag_index(2) | frag_count(2).
	udpFragmentHeader = 8
	// maxUDPFragments bounds the fragment count of a single message (65000 / (MinMTU - 34) = 293 <= 512).
	maxUDPFragments = 512
	// maxUDPPartialMessages caps concurrent incomplete fragmented unreliable messages per peer so tiny fragments with large frag_count cannot cause unbounded metadata allocation.
	maxUDPPartialMessages = 64
	// udpReassemblyTimeout expires incomplete unreliable messages so lost fragments do not occupy a peer's reassembly budget indefinitely.
	udpReassemblyTimeout = 5 * time.Second
)

func udpMaxUnfragmentedPayload(mtu int) int {
	return mtu - udpSealedHeader
}

func udpMaxFragmentData(mtu int) int {
	return mtu - udpSealedHeader - udpFragmentHeader
}

func encodeUDPReliablePayload(relSeq uint32, fragIdx, fragCount uint16, data []byte) []byte {
	b := make([]byte, udpReliableHeader+len(data))
	binary.BigEndian.PutUint32(b[0:4], relSeq)
	binary.BigEndian.PutUint16(b[4:6], fragIdx)
	binary.BigEndian.PutUint16(b[6:8], fragCount)
	copy(b[udpReliableHeader:], data)
	return b
}

func decodeUDPReliablePayload(b []byte) (relSeq uint32, fragIdx, fragCount uint16, data []byte, ok bool) {
	if len(b) < udpReliableHeader {
		return 0, 0, 0, nil, false
	}
	relSeq = binary.BigEndian.Uint32(b[0:4])
	fragIdx = binary.BigEndian.Uint16(b[4:6])
	fragCount = binary.BigEndian.Uint16(b[6:8])
	if relSeq == 0 || fragCount == 0 || fragCount > maxUDPFragments || fragIdx >= fragCount {
		return 0, 0, 0, nil, false
	}
	return relSeq, fragIdx, fragCount, b[udpReliableHeader:], true
}

func encodeUDPAckPayload(next uint32, mask uint64) []byte {
	b := make([]byte, udpAckPayloadSize)
	binary.BigEndian.PutUint32(b[0:4], next)
	binary.BigEndian.PutUint64(b[4:12], mask)
	return b
}

func decodeUDPAckPayload(b []byte) (next uint32, mask uint64, ok bool) {
	if len(b) != udpAckPayloadSize {
		return 0, 0, false
	}
	return binary.BigEndian.Uint32(b[0:4]), binary.BigEndian.Uint64(b[4:12]), true
}

func encodeUDPFragmentPayload(msgID uint32, fragIdx, fragCount uint16, data []byte) []byte {
	b := make([]byte, udpFragmentHeader+len(data))
	binary.BigEndian.PutUint32(b[0:4], msgID)
	binary.BigEndian.PutUint16(b[4:6], fragIdx)
	binary.BigEndian.PutUint16(b[6:8], fragCount)
	copy(b[udpFragmentHeader:], data)
	return b
}

func decodeUDPFragmentPayload(b []byte) (msgID uint32, fragIdx, fragCount uint16, data []byte, ok bool) {
	if len(b) < udpFragmentHeader {
		return 0, 0, 0, nil, false
	}
	msgID = binary.BigEndian.Uint32(b[0:4])
	fragIdx = binary.BigEndian.Uint16(b[4:6])
	fragCount = binary.BigEndian.Uint16(b[6:8])
	if msgID == 0 || fragCount == 0 || fragCount > maxUDPFragments || fragIdx >= fragCount {
		return 0, 0, 0, nil, false
	}
	return msgID, fragIdx, fragCount, b[udpFragmentHeader:], true
}

type fragKey struct {
	ch    Channel
	msgID uint32
}

type partialMessage struct {
	ch         Channel
	msgID      uint32
	count      uint16
	compressed bool
	parts      map[uint16][]byte
	bytes      int
	createdAt  time.Time
	seqOrder   uint64
}

// fragReassembler reassembles fragmented unreliable and unreliable-sequenced messages for one peer while enforcing a strict per-peer byte cap across both unreliable and reliable partial messages.
type fragReassembler struct {
	partials      map[fragKey]*partialMessage
	totalBytes    int
	reliableBytes int
	nextOrder     uint64
}

func (r *fragReassembler) pruneExpired(now time.Time) {
	for k, pm := range r.partials {
		if now.Sub(pm.createdAt) >= udpReassemblyTimeout {
			r.totalBytes -= pm.bytes
			delete(r.partials, k)
		}
	}
}

func (r *fragReassembler) pruneSequenced(ch Channel, seqHigh uint32) {
	for k, pm := range r.partials {
		if k.ch == ch && pm.msgID <= seqHigh {
			r.totalBytes -= pm.bytes
			delete(r.partials, k)
		}
	}
}

// evictOldestExcept removes the oldest incomplete unreliable message other than skip, reporting whether one was evicted.
func (r *fragReassembler) evictOldestExcept(skip fragKey, hasSkip bool) bool {
	var oldestKey fragKey
	var oldest *partialMessage
	for k, pm := range r.partials {
		if hasSkip && k == skip {
			continue
		}
		if oldest == nil || pm.seqOrder < oldest.seqOrder {
			oldestKey = k
			oldest = pm
		}
	}
	if oldest == nil {
		return false
	}
	r.totalBytes -= oldest.bytes
	delete(r.partials, oldestKey)
	return true
}

// evictFor evicts oldest unreliable partial messages until totalBytes + reliableBytes + extra + need <= maxBytes.
func (r *fragReassembler) evictFor(need, extra, maxBytes int, skip fragKey, hasSkip bool) bool {
	if maxBytes <= 0 {
		return true
	}
	for r.totalBytes+r.reliableBytes+extra+need > maxBytes {
		if !r.evictOldestExcept(skip, hasSkip) {
			return false
		}
	}
	return true
}

// add records one fragment of an unreliable or unreliable-sequenced message and returns the complete payload once all fragments have arrived.
func (r *fragReassembler) add(ch Channel, msgID uint32, fragIdx, fragCount uint16, compressed bool, data []byte, extraHeld, maxBytes int, now time.Time) ([]byte, bool) {
	r.pruneExpired(now)
	if len(data) > maxUDPPayloadSize {
		return nil, false
	}
	if fragCount == 1 {
		return slices.Clone(data), true
	}
	if len(data) == 0 {
		return nil, false // multi-fragment messages never carry empty fragments; reject to prevent zero-byte partial floods
	}
	key := fragKey{ch: ch, msgID: msgID}
	pm := r.partials[key]
	if pm != nil {
		if pm.count != fragCount || pm.compressed != compressed {
			return nil, false
		}
		if _, dup := pm.parts[fragIdx]; dup {
			return nil, false // duplicate fragment
		}
		if pm.bytes+len(data) > maxUDPPayloadSize {
			r.totalBytes -= pm.bytes
			delete(r.partials, key)
			return nil, false
		}
		if maxBytes > 0 && pm.bytes+len(data) > maxBytes {
			r.totalBytes -= pm.bytes
			delete(r.partials, key)
			return nil, false
		}
		if !r.evictFor(len(data), extraHeld, maxBytes, key, true) {
			r.totalBytes -= pm.bytes
			delete(r.partials, key)
			return nil, false
		}
	} else {
		if maxBytes > 0 && len(data) > maxBytes {
			return nil, false
		}
		for len(r.partials) >= maxUDPPartialMessages {
			if !r.evictOldestExcept(fragKey{}, false) {
				break
			}
		}
		if !r.evictFor(len(data), extraHeld, maxBytes, fragKey{}, false) {
			return nil, false
		}
		if r.partials == nil {
			r.partials = make(map[fragKey]*partialMessage)
		}
		r.nextOrder++
		pm = &partialMessage{
			ch:         ch,
			msgID:      msgID,
			count:      fragCount,
			compressed: compressed,
			parts:      make(map[uint16][]byte),
			createdAt:  now,
			seqOrder:   r.nextOrder,
		}
		r.partials[key] = pm
	}

	cp := slices.Clone(data)
	pm.parts[fragIdx] = cp
	pm.bytes += len(cp)
	r.totalBytes += len(cp)

	if len(pm.parts) < int(pm.count) {
		return nil, false
	}
	out := make([]byte, 0, pm.bytes)
	for i := range pm.count {
		out = append(out, pm.parts[i]...)
	}
	r.totalBytes -= pm.bytes
	delete(r.partials, key)
	return out, true
}

// reliableLane holds one reliable ordered stream and its in-order fragmented message assembler.
type reliableLane struct {
	stream         reliableStream
	fragMsgSeq     uint32
	fragCount      uint16
	fragNext       uint16
	fragCompressed bool
	fragBuf        []byte
	pending        []udpPendingRel
}

func (l *reliableLane) discardPartial(reasm *fragReassembler) {
	if len(l.fragBuf) > 0 {
		reasm.reliableBytes -= len(l.fragBuf)
		l.fragBuf = nil
	}
	l.fragMsgSeq = 0
	l.fragCount = 0
	l.fragNext = 0
	l.fragCompressed = false
}

// udpPeerState holds all per-peer reliable streams, unreliable-sequenced high-water marks, fragment reassembly state, and per-peer pacing/congestion state shared by UDPServer (one per session) and UDPClient (one for the server). Its owner serializes access with its mutex.
type udpPeerState struct {
	lanes            map[Channel]*reliableLane
	seqHigh          map[Channel]uint32
	lastAckSeq       map[Channel]uint32
	reasm            fragReassembler
	paced            bool
	rate             rateController
	unrelPending     []udpPendingUnrel
	unrelQueuedBytes int64
	relQueuedBytes   int64
	relOrder         []Channel
}

func (st *udpPeerState) lane(ch Channel) *reliableLane {
	if st.lanes == nil {
		st.lanes = make(map[Channel]*reliableLane)
	}
	ln := st.lanes[ch]
	if ln == nil {
		ln = &reliableLane{}
		ln.stream.init(reliableMaxBuffered)
		st.lanes[ch] = ln
	}
	return ln
}

func (st *udpPeerState) reliableOOOBytes() int {
	total := 0
	for _, ln := range st.lanes {
		total += ln.stream.oooBytes
	}
	return total
}

func (st *udpPeerState) otherReliableOOOBytes(except Channel) int {
	total := 0
	for ch, ln := range st.lanes {
		if ch != except {
			total += ln.stream.oooBytes
		}
	}
	return total
}

// partialBytes returns the total payload bytes currently held in incomplete fragmented messages and out-of-order reliable buffers for this peer.
func (st *udpPeerState) partialBytes() int {
	return st.reasm.totalBytes + st.reasm.reliableBytes + st.reliableOOOBytes()
}

// evictForReliableAssembly frees unreliable partials first, and if still over maxBytes evicts furthest-ahead out-of-order reliable segments so an in-order reliable fragment never deadlocks behind buffered future segments.
func (st *udpPeerState) evictForReliableAssembly(need, oooHeld, maxBytes int) bool {
	if st.reasm.evictFor(need, oooHeld, maxBytes, fragKey{}, false) {
		return true
	}
	if maxBytes <= 0 {
		return true
	}
	for st.reasm.totalBytes+st.reasm.reliableBytes+oooHeld+need > maxBytes {
		var victim *reliableLane
		var victimCh Channel
		for ch, ln := range st.lanes {
			if ln.stream.oooBytes == 0 || !ln.stream.hasEvictableOOO() {
				continue
			}
			if victim == nil || ln.stream.oooBytes > victim.stream.oooBytes || (ln.stream.oooBytes == victim.stream.oooBytes && ch > victimCh) {
				victim = ln
				victimCh = ch
			}
		}
		if victim == nil {
			return false
		}
		freed, ok := victim.stream.evictHighestOOO()
		if !ok {
			return false
		}
		oooHeld = max(0, oooHeld-freed)
	}
	return true
}

// prepareSend validates ch and payload, splits payloads above cfg.mtu() into numbered fragments, records reliable segments in the channel's reliableStream, and seals all resulting datagrams with fresh AEAD sequence numbers.
func (st *udpPeerState) prepareSend(
	ch Channel,
	payload []byte,
	cfg ChannelConfig,
	now time.Time,
	dir uint32,
	peer PeerID,
	dataTyp, relTyp, fragTyp byte,
	sendSeq *uint32,
	cipher *udpCipher,
) ([][]byte, error) {
	return st.prepareSendCompressed(ch, payload, false, cfg, now, dir, peer, dataTyp, relTyp, fragTyp, sendSeq, cipher)
}

// prepareSendCompressed is prepareSend setting wireFlagCompressed on the sealed channel byte (and preserving it on reliable retransmissions) when compressed is true.
func (st *udpPeerState) prepareSendCompressed(
	ch Channel,
	payload []byte,
	compressed bool,
	cfg ChannelConfig,
	now time.Time,
	dir uint32,
	peer PeerID,
	dataTyp, relTyp, fragTyp byte,
	sendSeq *uint32,
	cipher *udpCipher,
) ([][]byte, error) {
	if !cfg.allowsChannel(ch) {
		return nil, ErrInvalidPacket
	}
	if len(payload) > maxUDPPayloadSize {
		return nil, ErrPayloadTooLarge
	}
	var flags byte
	if compressed {
		flags = wireFlagCompressed
	}
	rawCh := byte(ch) | flags
	mtu := cfg.mtu()

	if ch.isUnreliable() {
		if len(payload) <= udpMaxUnfragmentedPayload(mtu) {
			seq, ok := nextSeq(sendSeq)
			if !ok {
				return nil, ErrSequenceExhausted
			}
			return [][]byte{cipher.sealRaw(nil, dir, dataTyp, peer, seq, rawCh, payload)}, nil
		}
		maxFrag := udpMaxFragmentData(mtu)
		count := (len(payload) + maxFrag - 1) / maxFrag
		if count > maxUDPFragments {
			return nil, ErrPayloadTooLarge
		}
		if uint64(*sendSeq)+uint64(count) > math.MaxUint32 {
			return nil, ErrSequenceExhausted
		}
		msgID := *sendSeq + 1
		dgrams := make([][]byte, 0, count)
		for i := range count {
			start := i * maxFrag
			end := min(start+maxFrag, len(payload))
			seq, _ := nextSeq(sendSeq)
			body := encodeUDPFragmentPayload(msgID, uint16(i), uint16(count), payload[start:end])
			dgrams = append(dgrams, cipher.sealRaw(nil, dir, fragTyp, peer, seq, rawCh, body))
		}
		return dgrams, nil
	}

	// Reliable ordered channel or extra reliable lane.
	maxFrag := udpMaxFragmentData(mtu)
	count := 1
	if len(payload) > maxFrag {
		count = (len(payload) + maxFrag - 1) / maxFrag
	}
	if count > maxUDPFragments {
		return nil, ErrPayloadTooLarge
	}
	ln := st.lane(ch)
	if !ln.stream.canSend(count) {
		return nil, ErrReliableBacklog
	}
	if uint64(*sendSeq)+uint64(count) > math.MaxUint32 {
		return nil, ErrSequenceExhausted
	}
	dgrams := make([][]byte, 0, count)
	for i := range count {
		var chunk []byte
		if len(payload) > 0 {
			start := i * maxFrag
			end := min(start+maxFrag, len(payload))
			chunk = payload[start:end]
		}
		seg := ln.stream.enqueueFlags(now, flags, func(relSeq uint32) []byte {
			return encodeUDPReliablePayload(relSeq, uint16(i), uint16(count), chunk)
		})
		seq, _ := nextSeq(sendSeq)
		dgrams = append(dgrams, cipher.sealRaw(nil, dir, relTyp, peer, seq, rawCh, seg.payload))
	}
	return dgrams, nil
}

func resolveUDPMaxInflated(maxInflated int) int {
	if maxInflated <= 0 || maxInflated > maxUDPPayloadSize {
		return maxUDPPayloadSize
	}
	return maxInflated
}

func (st *udpPeerState) handleData(ch Channel, aeadSeq uint32, pt []byte, from PeerID, cfg ChannelConfig, deliver func(Packet)) {
	st.handleDataCompressed(ch, aeadSeq, pt, false, from, cfg, maxUDPPayloadSize, nil, deliver)
}

func (st *udpPeerState) handleDataCompressed(ch Channel, aeadSeq uint32, pt []byte, compressed bool, from PeerID, cfg ChannelConfig, maxInflated int, onDecompRefused func(), deliver func(Packet)) {
	if !cfg.allowsChannel(ch) || !ch.isUnreliable() {
		return
	}
	if ch == ChannelUnreliableSequenced && aeadSeq <= st.seqHigh[ch] {
		return
	}
	var payload []byte
	if compressed {
		inflated, err := DecompressPayload(pt, resolveUDPMaxInflated(maxInflated))
		if err != nil {
			if onDecompRefused != nil {
				onDecompRefused()
			}
			return
		}
		payload = inflated
	} else {
		payload = slices.Clone(pt)
	}
	if ch == ChannelUnreliableSequenced {
		if st.seqHigh == nil {
			st.seqHigh = make(map[Channel]uint32)
		}
		st.seqHigh[ch] = aeadSeq
		st.reasm.pruneSequenced(ch, aeadSeq)
	}
	deliver(Packet{
		From:    from,
		Channel: ch,
		Payload: payload,
		Seq:     aeadSeq,
	})
}

func (st *udpPeerState) handleFragment(ch Channel, pt []byte, from PeerID, cfg ChannelConfig, now time.Time, deliver func(Packet)) {
	st.handleFragmentCompressed(ch, pt, false, from, cfg, now, maxUDPPayloadSize, nil, deliver)
}

func (st *udpPeerState) handleFragmentCompressed(ch Channel, pt []byte, compressed bool, from PeerID, cfg ChannelConfig, now time.Time, maxInflated int, onDecompRefused func(), deliver func(Packet)) {
	if !cfg.allowsChannel(ch) || !ch.isUnreliable() {
		return
	}
	msgID, fragIdx, fragCount, data, ok := decodeUDPFragmentPayload(pt)
	if !ok {
		return
	}
	if ch == ChannelUnreliableSequenced && msgID <= st.seqHigh[ch] {
		return
	}
	assembled, complete := st.reasm.add(ch, msgID, fragIdx, fragCount, compressed, data, st.reliableOOOBytes(), cfg.maxReassemblyBytes(), now)
	if !complete {
		return
	}
	if compressed {
		inflated, err := DecompressPayload(assembled, resolveUDPMaxInflated(maxInflated))
		if err != nil {
			if onDecompRefused != nil {
				onDecompRefused()
			}
			return
		}
		assembled = inflated
	}
	if ch == ChannelUnreliableSequenced {
		if msgID <= st.seqHigh[ch] {
			return
		}
		if st.seqHigh == nil {
			st.seqHigh = make(map[Channel]uint32)
		}
		st.seqHigh[ch] = msgID
		st.reasm.pruneSequenced(ch, msgID)
	}
	deliver(Packet{
		From:    from,
		Channel: ch,
		Payload: assembled,
		Seq:     msgID,
	})
}

func (st *udpPeerState) deliverReliableSegment(ch Channel, ln *reliableLane, from PeerID, raw []byte, flags byte, fromOOO bool, maxBytes int, maxInflated int, onDecompRefused func(), canDeliver func() bool, deliver func(Packet) bool) bool {
	relSeq, fragIdx, fragCount, data, ok := decodeUDPReliablePayload(raw)
	if !ok {
		return true
	}
	compressed := (flags & wireFlagCompressed) != 0
	if fragCount == 1 {
		if fromOOO && canDeliver != nil && !canDeliver() {
			return false
		}
		var payload []byte
		if compressed {
			inflated, err := DecompressPayload(data, resolveUDPMaxInflated(maxInflated))
			if err != nil {
				if onDecompRefused != nil {
					onDecompRefused()
				}
				if ln.fragCount != 0 {
					ln.discardPartial(&st.reasm)
				}
				return true
			}
			payload = inflated
		} else {
			payload = slices.Clone(data)
		}
		if !deliver(Packet{
			From:    from,
			Channel: ch,
			Payload: payload,
			Seq:     relSeq,
		}) {
			return false
		}
		if ln.fragCount != 0 {
			ln.discardPartial(&st.reasm)
		}
		return true
	}

	if len(data) == 0 {
		ln.discardPartial(&st.reasm)
		return true
	}

	oooHeld := st.reliableOOOBytes()
	if fromOOO {
		oooHeld = max(0, oooHeld-len(raw))
	}

	// Fragmented reliable message delivered in strict relSeq order.
	if fragIdx == 0 {
		if ln.fragCount != 0 {
			ln.discardPartial(&st.reasm)
		}
		if len(data) > maxUDPPayloadSize || (maxBytes > 0 && len(data) > maxBytes) {
			return true
		}
		if !st.evictForReliableAssembly(len(data), oooHeld, maxBytes) {
			return false
		}
		ln.fragMsgSeq = relSeq
		ln.fragCount = fragCount
		ln.fragNext = 1
		ln.fragCompressed = compressed
		ln.fragBuf = append(ln.fragBuf[:0], data...)
		st.reasm.reliableBytes += len(data)
		return true
	}

	if ln.fragCount != fragCount || fragIdx != ln.fragNext || compressed != ln.fragCompressed {
		ln.discardPartial(&st.reasm)
		return true
	}
	totalLen := len(ln.fragBuf) + len(data)
	if totalLen > maxUDPPayloadSize {
		ln.discardPartial(&st.reasm)
		return true
	}
	if fragIdx == fragCount-1 {
		if canDeliver != nil && !canDeliver() {
			if !fromOOO {
				_ = deliver(Packet{From: from, Channel: ch})
			}
			return false
		}
		full := make([]byte, totalLen)
		copy(full, ln.fragBuf)
		copy(full[len(ln.fragBuf):], data)
		if ln.fragCompressed {
			inflated, err := DecompressPayload(full, resolveUDPMaxInflated(maxInflated))
			if err != nil {
				if onDecompRefused != nil {
					onDecompRefused()
				}
				ln.discardPartial(&st.reasm)
				return true
			}
			full = inflated
		}
		msgSeq := ln.fragMsgSeq
		if !deliver(Packet{
			From:    from,
			Channel: ch,
			Payload: full,
			Seq:     msgSeq,
		}) {
			return false
		}
		ln.discardPartial(&st.reasm)
		return true
	}
	if maxBytes > 0 && totalLen > maxBytes {
		ln.discardPartial(&st.reasm)
		return true
	}
	if !st.evictForReliableAssembly(len(data), oooHeld, maxBytes) {
		return false
	}
	ln.fragBuf = append(ln.fragBuf, data...)
	st.reasm.reliableBytes += len(data)
	ln.fragNext++
	return true
}

func (st *udpPeerState) handleReliable(
	ch Channel,
	pt []byte,
	from PeerID,
	cfg ChannelConfig,
	dir uint32,
	peer PeerID,
	ackTyp byte,
	sendSeq *uint32,
	cipher *udpCipher,
	canDeliver func() bool,
	deliver func(Packet) bool,
) []byte {
	return st.handleReliableCompressed(ch, pt, false, from, cfg, dir, peer, ackTyp, sendSeq, cipher, maxUDPPayloadSize, nil, canDeliver, deliver)
}

func (st *udpPeerState) handleReliableCompressed(
	ch Channel,
	pt []byte,
	compressed bool,
	from PeerID,
	cfg ChannelConfig,
	dir uint32,
	peer PeerID,
	ackTyp byte,
	sendSeq *uint32,
	cipher *udpCipher,
	maxInflated int,
	onDecompRefused func(),
	canDeliver func() bool,
	deliver func(Packet) bool,
) []byte {
	if !cfg.allowsChannel(ch) || !ch.isReliable() {
		return nil
	}
	relSeq, _, _, _, ok := decodeUDPReliablePayload(pt)
	if !ok {
		return nil
	}
	ln := st.lane(ch)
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
	ln.stream.receiveFlags(relSeq, pt, flags, streamCap, func(_ uint32, segBody []byte, segFlags byte, fromOOO bool) bool {
		return st.deliverReliableSegment(ch, ln, from, segBody, segFlags, fromOOO, maxBytes, maxInflated, onDecompRefused, canDeliver, deliver)
	})
	if next, mask, ackReady := ln.stream.takeAck(); ackReady {
		if seq, ok := nextSeq(sendSeq); ok {
			return cipher.seal(nil, dir, ackTyp, peer, seq, ch, encodeUDPAckPayload(next, mask))
		}
	}
	return nil
}

func (st *udpPeerState) handleAck(ch Channel, aeadSeq uint32, pt []byte, cfg ChannelConfig, now time.Time) ackResult {
	if !cfg.allowsChannel(ch) || !ch.isReliable() {
		return ackResult{}
	}
	next, mask, ok := decodeUDPAckPayload(pt)
	if !ok {
		return ackResult{}
	}
	if aeadSeq > 0 && aeadSeq <= st.lastAckSeq[ch] {
		return ackResult{} // stale reordered ACK
	}
	if aeadSeq > 0 {
		if st.lastAckSeq == nil {
			st.lastAckSeq = make(map[Channel]uint32)
		}
		st.lastAckSeq[ch] = aeadSeq
	}
	if ln := st.lanes[ch]; ln != nil {
		res := ln.stream.ackMonotonic(next, mask, now)
		if st.paced {
			if res.hasRTT {
				st.rate.onRTT(now, res.lastRTT)
			}
			if res.ackedBytes > 0 {
				st.rate.onAcked(now, ch, res.ackedBytes, res.highestAcked)
			}
		}
		return res
	}
	return ackResult{}
}

// pump drains any buffered reliable segments that can now be delivered, flushes pending acknowledgements, retransmits overdue reliable segments with fresh AEAD sequence numbers, and expires stale partial unreliable messages.
func (st *udpPeerState) pump(
	from PeerID,
	cfg ChannelConfig,
	now time.Time,
	dir uint32,
	peer PeerID,
	relTyp, ackTyp byte,
	sendSeq *uint32,
	cipher *udpCipher,
	canDeliver func() bool,
	deliver func(Packet) bool,
) [][]byte {
	return st.pumpCompressed(from, cfg, now, dir, peer, relTyp, ackTyp, sendSeq, cipher, maxUDPPayloadSize, nil, canDeliver, deliver)
}

func (st *udpPeerState) pumpCompressed(
	from PeerID,
	cfg ChannelConfig,
	now time.Time,
	dir uint32,
	peer PeerID,
	relTyp, ackTyp byte,
	sendSeq *uint32,
	cipher *udpCipher,
	maxInflated int,
	onDecompRefused func(),
	canDeliver func() bool,
	deliver func(Packet) bool,
) [][]byte {
	st.reasm.pruneExpired(now)
	if len(st.lanes) == 0 {
		return nil
	}
	chs := make([]Channel, 0, len(st.lanes))
	for ch := range st.lanes {
		chs = append(chs, ch)
	}
	slices.Sort(chs)
	maxBytes := cfg.maxReassemblyBytes()
	var out [][]byte
	for _, ch := range chs {
		ln := st.lanes[ch]
		ln.stream.drainBufferedFlags(func(_ uint32, segBody []byte, segFlags byte, fromOOO bool) bool {
			return st.deliverReliableSegment(ch, ln, from, segBody, segFlags, fromOOO, maxBytes, maxInflated, onDecompRefused, canDeliver, deliver)
		})
		if next, mask, ok := ln.stream.takeAck(); ok {
			if seq, ok := nextSeq(sendSeq); ok {
				out = append(out, cipher.seal(nil, dir, ackTyp, peer, seq, ch, encodeUDPAckPayload(next, mask)))
			}
		}
		ln.stream.forEachRetransmit(now, reliableMaxRetransmits, func(seg *reliableSegment) bool {
			seq, ok := nextSeq(sendSeq)
			if !ok {
				return false
			}
			out = append(out, cipher.sealRaw(nil, dir, relTyp, peer, seq, byte(ch)|seg.flags, seg.payload))
			return true
		})
	}
	return out
}
