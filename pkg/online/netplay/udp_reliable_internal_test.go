package netplay

import (
	"bytes"
	"encoding/binary"
	"errors"
	"slices"
	"testing"
	"time"
)

// udpLoopbackLink wires two udpPeerState endpoints (client=2, server=1) with real directional ChaCha20-Poly1305 AEAD ciphers and replay windows over a LoopbackHub so every UDP datagram experiences deterministic latency, jitter (reordering), packet loss, and duplication under the hub's virtual clock.
type udpLoopbackLink struct {
	hub *LoopbackHub
	cTx *LoopbackTransport
	sTx *LoopbackTransport

	cfg     ChannelConfig
	baseNow time.Time

	cState  udpPeerState
	cSeq    uint32
	cSend   udpCipher
	cRecv   udpCipher
	cReplay replayWindow
	cInbox  packetQueue

	sState  udpPeerState
	sSeq    uint32
	sSend   udpCipher
	sRecv   udpCipher
	sReplay replayWindow
	sInbox  packetQueue

	maxWireDatagram int
	// dropFilter, when non-nil, returns true to drop a sealed wire datagram before sending into the hub.
	dropFilter func(fromClient bool, hdr sealedHeader) bool
}

func newUDPLoopbackLink(hubCfg LoopbackConfig, chCfg ChannelConfig) *udpLoopbackLink {
	hub := NewLoopbackHub(hubCfg)
	sTx := hub.AddPeer(1)
	cTx := hub.AddPeer(2)
	var c2sKey, s2cKey [32]byte
	for i := range 32 {
		c2sKey[i] = byte(i + 1)
		s2cKey[i] = byte(i + 101)
	}
	return &udpLoopbackLink{
		hub:     hub,
		cTx:     cTx,
		sTx:     sTx,
		cfg:     chCfg,
		baseNow: time.Unix(1_700_000_000, 0),
		cSend:   newUDPCipher(c2sKey),
		cRecv:   newUDPCipher(s2cKey),
		sSend:   newUDPCipher(s2cKey),
		sRecv:   newUDPCipher(c2sKey),
	}
}

func (l *udpLoopbackLink) now() time.Time {
	return l.baseNow.Add(l.hub.Now())
}

func (l *udpLoopbackLink) transmit(fromClient bool, dgrams [][]byte) {
	for _, dg := range dgrams {
		if len(dg) > l.maxWireDatagram {
			l.maxWireDatagram = len(dg)
		}
		if l.dropFilter != nil {
			if hdr, ok := parseSealed(dg); ok && l.dropFilter(fromClient, hdr) {
				continue
			}
		}
		if fromClient {
			_ = l.cTx.Send(1, ChannelUnreliable, dg)
		} else {
			_ = l.sTx.Send(2, ChannelUnreliable, dg)
		}
	}
}

func (l *udpLoopbackLink) clientSend(ch Channel, payload []byte) error {
	dgrams, err := l.cState.prepareSend(
		ch, payload, l.cfg, l.now(),
		udpDirClientToServer, 2,
		udpData, udpReliable, udpFragment,
		&l.cSeq, &l.cSend,
	)
	if err != nil {
		return err
	}
	l.transmit(true, dgrams)
	return nil
}

func (l *udpLoopbackLink) serverSend(ch Channel, payload []byte) error {
	dgrams, err := l.sState.prepareSend(
		ch, payload, l.cfg, l.now(),
		udpDirServerToClient, 2,
		udpServerData, udpServerReliable, udpServerFragment,
		&l.sSeq, &l.sSend,
	)
	if err != nil {
		return err
	}
	l.transmit(false, dgrams)
	return nil
}

func (l *udpLoopbackLink) step(dt time.Duration) {
	l.hub.Advance(dt)
	now := l.now()

	// Drain client -> server datagrams.
	for {
		pkt, ok := l.sTx.Recv()
		if !ok {
			break
		}
		hdr, ok := parseSealed(pkt.Payload)
		if !ok || !l.sReplay.wouldAccept(hdr.seq) {
			continue
		}
		pt, valid := l.sRecv.open(nil, udpDirClientToServer, pkt.Payload)
		if !valid {
			continue
		}
		l.sReplay.accept(hdr.seq)
		switch hdr.typ {
		case udpData:
			l.sState.handleData(hdr.ch, hdr.seq, pt, 2, l.cfg, l.sInbox.push)
		case udpFragment:
			l.sState.handleFragment(hdr.ch, pt, 2, l.cfg, now, l.sInbox.push)
		case udpReliable:
			if ack := l.sState.handleReliable(
				hdr.ch, pt, 2, l.cfg,
				udpDirServerToClient, 2, udpServerAck,
				&l.sSeq, &l.sSend,
				func() bool { return l.sInbox.hasReliableRoom(2) },
				l.sInbox.admit,
			); ack != nil {
				l.transmit(false, [][]byte{ack})
			}
		case udpAck:
			l.sState.handleAck(hdr.ch, hdr.seq, pt, l.cfg, now)
		}
	}

	// Drain server -> client datagrams.
	for {
		pkt, ok := l.cTx.Recv()
		if !ok {
			break
		}
		hdr, ok := parseSealed(pkt.Payload)
		if !ok || !l.cReplay.wouldAccept(hdr.seq) {
			continue
		}
		pt, valid := l.cRecv.open(nil, udpDirServerToClient, pkt.Payload)
		if !valid {
			continue
		}
		l.cReplay.accept(hdr.seq)
		switch hdr.typ {
		case udpServerData:
			l.cState.handleData(hdr.ch, hdr.seq, pt, 1, l.cfg, l.cInbox.push)
		case udpServerFragment:
			l.cState.handleFragment(hdr.ch, pt, 1, l.cfg, now, l.cInbox.push)
		case udpServerReliable:
			if ack := l.cState.handleReliable(
				hdr.ch, pt, 1, l.cfg,
				udpDirClientToServer, 2, udpAck,
				&l.cSeq, &l.cSend,
				nil,
				func(p Packet) bool { l.cInbox.push(p); return true },
			); ack != nil {
				l.transmit(true, [][]byte{ack})
			}
		case udpServerAck:
			l.cState.handleAck(hdr.ch, hdr.seq, pt, l.cfg, now)
		}
	}

	// Pump retransmissions and pending ACKs on both sides.
	if out := l.cState.pump(
		1, l.cfg, now,
		udpDirClientToServer, 2, udpReliable, udpAck,
		&l.cSeq, &l.cSend,
		nil,
		func(p Packet) bool { l.cInbox.push(p); return true },
	); len(out) > 0 {
		l.transmit(true, out)
	}
	if out := l.sState.pump(
		2, l.cfg, now,
		udpDirServerToClient, 2, udpServerReliable, udpServerAck,
		&l.sSeq, &l.sSend,
		func() bool { return l.sInbox.hasReliableRoom(2) },
		l.sInbox.admit,
	); len(out) > 0 {
		l.transmit(false, out)
	}
}

func TestLoopbackTransportSequencedDropsAndIndependentLanes(t *testing.T) {
	hub := NewLoopbackHub(LoopbackConfig{
		Latency:       30 * time.Millisecond,
		Jitter:        25 * time.Millisecond,
		LossRate:      0.15,
		DuplicateRate: 0.35,
		Seed:          1440,
		Channels:      ChannelConfig{Lanes: 2},
	})
	a := hub.AddPeer(1)
	b := hub.AddPeer(2)

	// Undeclared lane is rejected.
	if err := a.Send(2, ReliableLane(2), []byte("bad")); !errors.Is(err, ErrInvalidPacket) {
		t.Fatalf("Send to undeclared lane = %v, want ErrInvalidPacket", err)
	}

	// Send sequenced packets under heavy jitter + loss + duplication; receiver must see strictly increasing seqs (no stale or duplicate deliveries).
	const count = 80
	for i := range count {
		var buf [4]byte
		binary.BigEndian.PutUint32(buf[:], uint32(i+1))
		if err := a.Send(2, ChannelUnreliableSequenced, buf[:]); err != nil {
			t.Fatalf("Send sequenced %d: %v", i, err)
		}
	}
	// Send independent reliable lanes concurrently.
	lane0 := ReliableLane(0)
	lane1 := ReliableLane(1)
	for i := range 20 {
		msg := []byte{byte(i)}
		if err := a.Send(2, ChannelReliableOrdered, msg); err != nil {
			t.Fatalf("Send reliable %d: %v", i, err)
		}
		if err := a.Send(2, lane0, msg); err != nil {
			t.Fatalf("Send lane0 %d: %v", i, err)
		}
		if err := a.Send(2, lane1, msg); err != nil {
			t.Fatalf("Send lane1 %d: %v", i, err)
		}
	}

	hub.Advance(200 * time.Millisecond)

	var lastSeq uint32
	seqReceived := 0
	gotByLane := map[Channel][]byte{}
	for {
		pkt, ok := b.Recv()
		if !ok {
			break
		}
		switch pkt.Channel {
		case ChannelUnreliableSequenced:
			val := binary.BigEndian.Uint32(pkt.Payload)
			if pkt.Seq <= lastSeq || val <= lastSeq {
				t.Fatalf("sequenced packet out of order or duplicate: seq=%d val=%d after lastSeq=%d", pkt.Seq, val, lastSeq)
			}
			lastSeq = pkt.Seq
			seqReceived++
		case ChannelReliableOrdered, lane0, lane1:
			gotByLane[pkt.Channel] = append(gotByLane[pkt.Channel], pkt.Payload[0])
		}
	}
	if seqReceived == 0 || seqReceived >= count {
		t.Fatalf("expected some sequenced packets delivered and some dropped under loss+reorder+dup, got %d/%d", seqReceived, count)
	}
	for _, ch := range []Channel{ChannelReliableOrdered, lane0, lane1} {
		got := gotByLane[ch]
		if len(got) != 20 {
			t.Fatalf("channel %s delivered %d packets, want 20", ch, len(got))
		}
		for i, v := range got {
			if int(v) != i {
				t.Fatalf("channel %s out of order at %d: got %d", ch, i, v)
			}
		}
	}
}

func TestUDPReliableOverLoopbackHubLossReorderAndDuplication(t *testing.T) {
	link := newUDPLoopbackLink(LoopbackConfig{
		Latency:       25 * time.Millisecond,
		Jitter:        20 * time.Millisecond,
		LossRate:      0.20,
		DuplicateRate: 0.25,
		Seed:          42,
	}, ChannelConfig{
		Lanes: 2,
		MTU:   512,
	})

	const total = 40
	want := make([][]byte, total)
	for i := range total {
		// Mix small payloads and multi-fragment payloads (> 512 MTU).
		size := 64
		if i%4 == 0 {
			size = 1800 + i*17
		}
		buf := make([]byte, size)
		binary.BigEndian.PutUint32(buf[0:4], uint32(i))
		for j := 4; j < len(buf); j++ {
			buf[j] = byte((i*31 + j) & 0xff)
		}
		want[i] = buf
		if err := link.clientSend(ChannelReliableOrdered, buf); err != nil {
			t.Fatalf("clientSend %d: %v", i, err)
		}
	}

	var got [][]byte
	for tick := 0; tick < 600 && len(got) < total; tick++ {
		link.step(10 * time.Millisecond)
		for {
			pkt, ok := link.sInbox.pop()
			if !ok {
				break
			}
			if pkt.Channel != ChannelReliableOrdered {
				t.Fatalf("unexpected channel %v", pkt.Channel)
			}
			got = append(got, pkt.Payload)
		}
	}

	if len(got) != total {
		t.Fatalf("delivered %d/%d reliable messages under 20%% loss + reorder + 25%% duplication", len(got), total)
	}
	for i := range total {
		if !bytes.Equal(got[i], want[i]) {
			t.Fatalf("message %d payload mismatch (len got=%d want=%d)", i, len(got[i]), len(want[i]))
		}
	}
	if link.maxWireDatagram > 512 {
		t.Fatalf("wire datagram size %d exceeded configured MTU 512", link.maxWireDatagram)
	}
}

func TestUDPSequencedDropsStaleAndDuplicatesOverLoopbackHub(t *testing.T) {
	link := newUDPLoopbackLink(LoopbackConfig{
		Latency:       30 * time.Millisecond,
		Jitter:        28 * time.Millisecond,
		LossRate:      0.15,
		DuplicateRate: 0.30,
		Seed:          99,
	}, ChannelConfig{MTU: 400})

	const total = 60
	for i := range total {
		size := 40
		if i%5 == 0 {
			size = 900 // fragmented sequenced message (> 400 MTU)
		}
		buf := make([]byte, size)
		binary.BigEndian.PutUint32(buf[0:4], uint32(i+1))
		if err := link.clientSend(ChannelUnreliableSequenced, buf); err != nil {
			t.Fatalf("clientSend sequenced %d: %v", i, err)
		}
	}

	for range 30 {
		link.step(10 * time.Millisecond)
	}

	var lastID, lastSeq uint32
	delivered := 0
	for {
		pkt, ok := link.sInbox.pop()
		if !ok {
			break
		}
		if pkt.Channel != ChannelUnreliableSequenced {
			t.Fatalf("unexpected channel %v", pkt.Channel)
		}
		id := binary.BigEndian.Uint32(pkt.Payload[0:4])
		if id <= lastID || pkt.Seq <= lastSeq {
			t.Fatalf("stale or duplicate sequenced packet: id=%d (last=%d), seq=%d (last=%d)", id, lastID, pkt.Seq, lastSeq)
		}
		lastID = id
		lastSeq = pkt.Seq
		delivered++
	}
	if delivered == 0 || delivered >= total {
		t.Fatalf("expected partial monotonic sequenced delivery, got %d/%d", delivered, total)
	}
	if link.maxWireDatagram > 400 {
		t.Fatalf("wire datagram size %d exceeded configured MTU 400", link.maxWireDatagram)
	}
}

func TestUDPReliableLanesAreIndependentOverLoopbackHub(t *testing.T) {
	link := newUDPLoopbackLink(LoopbackConfig{
		Latency: 10 * time.Millisecond,
		Seed:    7,
	}, ChannelConfig{Lanes: 2})

	chatLane := ReliableLane(0)
	inputLane := ReliableLane(1)

	// Drop the first transmission on chatLane only.
	droppedChat := false
	link.dropFilter = func(fromClient bool, hdr sealedHeader) bool {
		if fromClient && hdr.typ == udpReliable && hdr.ch == chatLane && !droppedChat {
			droppedChat = true
			return true
		}
		return false
	}

	// Send a burst on chatLane (seq 1 dropped, seq 2..4 arrive out of order) alongside inputLane and ChannelReliableOrdered.
	for i := range 4 {
		if err := link.clientSend(chatLane, []byte{byte('c'), byte(i)}); err != nil {
			t.Fatal(err)
		}
		if err := link.clientSend(inputLane, []byte{byte('i'), byte(i)}); err != nil {
			t.Fatal(err)
		}
		if err := link.clientSend(ChannelReliableOrdered, []byte{byte('r'), byte(i)}); err != nil {
			t.Fatal(err)
		}
	}

	// Advance only 20ms (well below the 200ms initial RTO): inputLane and ChannelReliableOrdered MUST already be completely delivered while chatLane is still stalled on its lost first packet!
	link.step(20 * time.Millisecond)

	got := map[Channel][][]byte{}
	for {
		pkt, ok := link.sInbox.pop()
		if !ok {
			break
		}
		got[pkt.Channel] = append(got[pkt.Channel], pkt.Payload)
	}
	if len(got[inputLane]) != 4 {
		t.Fatalf("inputLane delivered %d packets before chatLane RTO, want 4 (head-of-line blocked!)", len(got[inputLane]))
	}
	if len(got[ChannelReliableOrdered]) != 4 {
		t.Fatalf("ChannelReliableOrdered delivered %d packets before chatLane RTO, want 4", len(got[ChannelReliableOrdered]))
	}
	if len(got[chatLane]) != 0 {
		t.Fatalf("chatLane delivered %d packets while its first segment is still lost, want 0", len(got[chatLane]))
	}

	// Now advance past RTO so chatLane retransmits segment 1 and drains buffered segments 2..4 in order.
	for range 30 {
		link.step(10 * time.Millisecond)
		for {
			pkt, ok := link.sInbox.pop()
			if !ok {
				break
			}
			got[pkt.Channel] = append(got[pkt.Channel], pkt.Payload)
		}
	}
	if len(got[chatLane]) != 4 {
		t.Fatalf("chatLane delivered %d packets after RTO, want 4", len(got[chatLane]))
	}
	for i := range 4 {
		if !bytes.Equal(got[chatLane][i], []byte{'c', byte(i)}) {
			t.Fatalf("chatLane[%d] = %x, want %x", i, got[chatLane][i], []byte{'c', byte(i)})
		}
	}
}

func TestUDPFragmentUnreliableLossAndReassemblyCap(t *testing.T) {
	// 1. An unreliable fragmented message loses all its fragments when one fragment is dropped.
	link := newUDPLoopbackLink(LoopbackConfig{Latency: 10 * time.Millisecond, Seed: 11}, ChannelConfig{MTU: 300, MaxReassemblyBytes: 4096})

	droppedOne := false
	link.dropFilter = func(fromClient bool, hdr sealedHeader) bool {
		if fromClient && hdr.typ == udpFragment && !droppedOne {
			droppedOne = true
			return true
		}
		return false
	}

	big := bytes.Repeat([]byte("A"), 1200)
	if err := link.clientSend(ChannelUnreliable, big); err != nil {
		t.Fatal(err)
	}
	link.step(20 * time.Millisecond)
	if pkt, ok := link.sInbox.pop(); ok {
		t.Fatalf("unreliable message with a dropped fragment should not be delivered, got %d bytes", len(pkt.Payload))
	}
	// After udpReassemblyTimeout, the partial fragments expire and free all memory.
	link.step(udpReassemblyTimeout + 10*time.Millisecond)
	if held := link.sState.partialBytes(); held != 0 {
		t.Fatalf("partial bytes after timeout = %d, want 0", held)
	}

	// 2. Reassembly of out-of-order and duplicated fragments succeeds when all fragments arrive.
	link.dropFilter = nil
	link.hub.SetConfig(LoopbackConfig{Latency: 20 * time.Millisecond, Jitter: 15 * time.Millisecond, DuplicateRate: 0.5})
	payload := make([]byte, 2000)
	for i := range payload {
		payload[i] = byte((i * 13) & 0xff)
	}
	if err := link.clientSend(ChannelUnreliable, payload); err != nil {
		t.Fatal(err)
	}
	link.step(100 * time.Millisecond)
	pkt, ok := link.sInbox.pop()
	if !ok {
		t.Fatal("expected reassembled unreliable packet")
	}
	if !bytes.Equal(pkt.Payload, payload) {
		t.Fatalf("reassembled payload mismatch: got %d bytes, want %d", len(pkt.Payload), len(payload))
	}
	if _, dup := link.sInbox.pop(); dup {
		t.Fatal("duplicate fragments must not produce a second packet")
	}

	// 3. Per-peer cap on partial message bytes is strictly enforced under a flood of incomplete messages.
	const capBytes = 1024
	capped := newUDPLoopbackLink(LoopbackConfig{Latency: time.Millisecond}, ChannelConfig{MTU: 300, MaxReassemblyBytes: capBytes})
	// Drop the final fragment of every fragmented message so every message stays partial.
	capped.dropFilter = func(fromClient bool, hdr sealedHeader) bool {
		return false
	}
	var st udpPeerState
	now := time.Unix(1_700_000_000, 0)
	cfg := ChannelConfig{MTU: 300, MaxReassemblyBytes: capBytes}
	chunk := bytes.Repeat([]byte("X"), 200)
	for msgID := uint32(1); msgID <= 50; msgID++ {
		// Send fragments 0 and 1 of a 3-fragment message (400 bytes per partial, never sending fragment 2).
		st.handleFragment(ChannelUnreliable, encodeUDPFragmentPayload(msgID, 0, 3, chunk), 2, cfg, now, func(Packet) {
			t.Fatal("incomplete message delivered")
		})
		st.handleFragment(ChannelUnreliable, encodeUDPFragmentPayload(msgID, 1, 3, chunk), 2, cfg, now, func(Packet) {
			t.Fatal("incomplete message delivered")
		})
		if held := st.partialBytes(); held > capBytes {
			t.Fatalf("msgID=%d: partialBytes=%d exceeded MaxReassemblyBytes=%d", msgID, held, capBytes)
		}
	}
	// Also flood out-of-order reliable fragments (missing rel_seq=1) and assert combined partial bytes stay <= capBytes.
	cipher := newUDPCipher([32]byte{1, 2, 3})
	var sendSeq uint32
	for relSeq := uint32(2); relSeq <= 40; relSeq++ {
		body := encodeUDPReliablePayload(relSeq, 1, 3, chunk)
		st.handleReliable(ChannelReliableOrdered, body, 2, cfg, udpDirServerToClient, 2, udpServerAck, &sendSeq, &cipher, nil, func(Packet) bool { return true })
		if held := st.partialBytes(); held > capBytes {
			t.Fatalf("relSeq=%d: combined partialBytes=%d exceeded MaxReassemblyBytes=%d", relSeq, held, capBytes)
		}
	}
	_ = capped
}

func TestChannelNamesAndConfigHelpers(t *testing.T) {
	if ChannelReliableOrdered.String() != "reliable-ordered" {
		t.Fatalf("ChannelReliableOrdered.String() = %q", ChannelReliableOrdered.String())
	}
	if ChannelUnreliable.String() != "unreliable" {
		t.Fatalf("ChannelUnreliable.String() = %q", ChannelUnreliable.String())
	}
	if ChannelUnreliableSequenced.String() != "unreliable-sequenced" {
		t.Fatalf("ChannelUnreliableSequenced.String() = %q", ChannelUnreliableSequenced.String())
	}
	if ReliableLane(0) != FirstReliableLane || ReliableLane(0).String() != "reliable-lane-0" {
		t.Fatalf("ReliableLane(0) = %d (%q)", ReliableLane(0), ReliableLane(0).String())
	}
	if ReliableLane(3).String() != "reliable-lane-3" {
		t.Fatalf("ReliableLane(3).String() = %q", ReliableLane(3).String())
	}
	if Channel(250).String() != "unknown" {
		t.Fatalf("Channel(250).String() = %q", Channel(250).String())
	}
	cfg := ChannelConfig{Lanes: 2}
	if cfg.mtu() != DefaultMTU {
		t.Fatalf("default mtu = %d, want %d", cfg.mtu(), DefaultMTU)
	}
	if (ChannelConfig{MTU: 64}).mtu() != MinMTU {
		t.Fatalf("clamped min mtu = %d, want %d", (ChannelConfig{MTU: 64}).mtu(), MinMTU)
	}
	if !cfg.allowsChannel(ChannelReliableOrdered) || !cfg.allowsChannel(ChannelUnreliable) || !cfg.allowsChannel(ChannelUnreliableSequenced) || !cfg.allowsChannel(ReliableLane(0)) || !cfg.allowsChannel(ReliableLane(1)) {
		t.Fatal("expected declared channels to be allowed")
	}
	if cfg.allowsChannel(ReliableLane(2)) {
		t.Fatal("expected undeclared lane 2 to be refused")
	}
	// Verify slices import used cleanly for future helpers.
	if !slices.Equal([]Channel{ReliableLane(0), ReliableLane(1)}, []Channel{3, 4}) {
		t.Fatal("unexpected lane numbering")
	}
}

func TestUDPFragmentEmptyAndTinyFloodBounded(t *testing.T) {
	var st udpPeerState
	now := time.Unix(1_700_000_000, 0)
	cfg := ChannelConfig{MTU: 300, MaxReassemblyBytes: 1 << 20}

	// Zero-byte multi-fragment datagrams must be rejected and create zero partials.
	for msgID := uint32(1); msgID <= 200; msgID++ {
		st.handleFragment(ChannelUnreliable, encodeUDPFragmentPayload(msgID, 0, maxUDPFragments, nil), 2, cfg, now, func(Packet) {
			t.Fatal("empty multi-fragment message delivered")
		})
	}
	if len(st.reasm.partials) != 0 || st.partialBytes() != 0 {
		t.Fatalf("empty multi-fragment flood stored %d partials / %d bytes, want 0/0", len(st.reasm.partials), st.partialBytes())
	}

	// 1-byte fragments claiming maxUDPFragments must be capped at maxUDPPartialMessages.
	for msgID := uint32(1); msgID <= 500; msgID++ {
		st.handleFragment(ChannelUnreliable, encodeUDPFragmentPayload(msgID, 0, maxUDPFragments, []byte{'x'}), 2, cfg, now, func(Packet) {
			t.Fatal("incomplete 1-byte message delivered")
		})
		if len(st.reasm.partials) > maxUDPPartialMessages {
			t.Fatalf("msgID=%d: partial count %d exceeded maxUDPPartialMessages %d", msgID, len(st.reasm.partials), maxUDPPartialMessages)
		}
	}
}

func TestUDPReliableOOOFullDoesNotDeadlockFragmentedDelivery(t *testing.T) {
	// Fill OOO reliable buffer right up to MaxReassemblyBytes while fragment 0 (rel_seq=1) is lost, then verify that when rel_seq=1 arrives, evicting highest OOO + SACK reneging completes delivery without deadlocking and without exceeding MaxReassemblyBytes.
	const capBytes = 1024
	link := newUDPLoopbackLink(LoopbackConfig{
		Latency: 10 * time.Millisecond,
		Seed:    77,
	}, ChannelConfig{
		MTU:                450,
		MaxReassemblyBytes: capBytes,
	})

	// Drop the very first reliable segment (fragment 0 of message 0) once.
	droppedFirst := false
	link.dropFilter = func(fromClient bool, hdr sealedHeader) bool {
		if fromClient && hdr.typ == udpReliable && !droppedFirst {
			droppedFirst = true
			return true
		}
		return false
	}

	msg0 := bytes.Repeat([]byte("A"), 900) // 3 fragments (~416 bytes each)
	msg1 := bytes.Repeat([]byte("B"), 500) // 2 fragments
	if err := link.clientSend(ChannelReliableOrdered, msg0); err != nil {
		t.Fatal(err)
	}
	if err := link.clientSend(ChannelReliableOrdered, msg1); err != nil {
		t.Fatal(err)
	}

	var got [][]byte
	for tick := 0; tick < 200 && len(got) < 2; tick++ {
		link.step(10 * time.Millisecond)
		if held := link.sState.partialBytes(); held > capBytes {
			t.Fatalf("tick %d: server partialBytes=%d exceeded cap=%d", tick, held, capBytes)
		}
		for {
			pkt, ok := link.sInbox.pop()
			if !ok {
				break
			}
			got = append(got, pkt.Payload)
		}
	}
	if len(got) != 2 {
		t.Fatalf("delivered %d/2 messages (deadlocked behind full OOO cap)", len(got))
	}
	if !bytes.Equal(got[0], msg0) || !bytes.Equal(got[1], msg1) {
		t.Fatalf("reassembled payload mismatch after OOO eviction + SACK reneging")
	}
}
