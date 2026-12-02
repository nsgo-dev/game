//go:build !js

package netplay

import (
	"bytes"
	"encoding/binary"
	"errors"
	stdnet "net"
	"sync"
	"testing"
	"time"
)

type udpRollbackSim struct {
	tick uint32
	acc  uint64
}

func (s *udpRollbackSim) Step(inputs []InputFrame) {
	s.tick++
	for _, in := range inputs {
		s.acc = s.acc*131 + uint64(in.Peer)*17 + in.Bits*31 + uint64(s.tick)
	}
}

func (s *udpRollbackSim) Checksum() uint64 {
	return s.acc ^ (uint64(s.tick) << 32)
}

func (s *udpRollbackSim) Save() []byte {
	var b [12]byte
	binary.BigEndian.PutUint32(b[0:4], s.tick)
	binary.BigEndian.PutUint64(b[4:12], s.acc)
	return b[:]
}

func (s *udpRollbackSim) Load(data []byte) error {
	if len(data) != 12 {
		return errors.New("bad state")
	}
	s.tick = binary.BigEndian.Uint32(data[0:4])
	s.acc = binary.BigEndian.Uint64(data[4:12])
	return nil
}

// udpTestProxy forwards datagrams between a UDPClient and a UDPServer while recording max datagram size and optionally dropping selected datagrams deterministically.
type udpTestProxy struct {
	conn       stdnet.PacketConn
	serverAddr *stdnet.UDPAddr

	mu       sync.Mutex
	client   stdnet.Addr
	maxSize  int
	count    int
	dropPred func(fromClient bool, count int, dgram []byte) bool
}

func newUDPTestProxy(t *testing.T, serverAddr stdnet.Addr, dropPred func(fromClient bool, count int, dgram []byte) bool) *udpTestProxy {
	t.Helper()
	pc, err := stdnet.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	sa, err := stdnet.ResolveUDPAddr("udp", serverAddr.String())
	if err != nil {
		_ = pc.Close()
		t.Fatal(err)
	}
	p := &udpTestProxy{
		conn:       pc,
		serverAddr: sa,
		dropPred:   dropPred,
	}
	go p.loop()
	t.Cleanup(func() { _ = pc.Close() })
	return p
}

func (p *udpTestProxy) addr() string { return p.conn.LocalAddr().String() }

func (p *udpTestProxy) maxDatagramSize() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.maxSize
}

func (p *udpTestProxy) loop() {
	buf := make([]byte, 65535)
	for {
		n, from, err := p.conn.ReadFrom(buf)
		if err != nil {
			return
		}
		dgram := append([]byte(nil), buf[:n]...)
		p.mu.Lock()
		if n > p.maxSize {
			p.maxSize = n
		}
		fromServer := sameUDPAddr(from, p.serverAddr)
		if !fromServer {
			p.client = from
		}
		cli := p.client
		p.count++
		cnt := p.count
		drop := p.dropPred != nil && p.dropPred(!fromServer, cnt, dgram)
		p.mu.Unlock()
		if drop {
			continue
		}
		if fromServer {
			if cli != nil {
				_, _ = p.conn.WriteTo(dgram, cli)
			}
		} else {
			_, _ = p.conn.WriteTo(dgram, p.serverAddr)
		}
	}
}

func awaitUDPCheck(t *testing.T, timeout time.Duration, desc string, fn func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for {
		if fn() {
			return
		}
		if !time.Now().Before(deadline) {
			t.Fatalf("timed out waiting for %s", desc)
		}
		time.Sleep(2 * time.Millisecond)
	}
}

func TestLockstepDirectlyOnUDPServerAndClient(t *testing.T) {
	srv := listenUDPServer(t, Auth{})

	// Drop 1 out of every 7 reliable datagrams to prove direct UDP retransmission keeps Lockstep running.
	proxy := newUDPTestProxy(t, srv.Addr(), func(fromClient bool, count int, dgram []byte) bool {
		if len(dgram) > 0 && (dgram[0] == udpReliable || dgram[0] == udpServerReliable || dgram[0] == udpPacked || dgram[0] == udpServerPacked) {
			return count%7 == 0
		}
		return false
	})

	cli, err := DialUDP(proxy.addr(), srv.PublicKey(), []byte("tok"))
	if err != nil {
		t.Fatalf("DialUDP: %v", err)
	}
	defer func() { _ = cli.Close() }()

	simSrv := &udpRollbackSim{}
	simCli := &udpRollbackSim{}
	lsSrv := NewLockstepSession(LockstepConfig{Transport: srv, Sim: simSrv, ChecksumInterval: 5})
	lsCli := NewLockstepSession(LockstepConfig{Transport: cli, Sim: simCli, ChecksumInterval: 5})

	const ticks = 40
	var sentSrv, sentCli uint32
	awaitUDPCheck(t, 10*time.Second, "direct UDP lockstep session to complete", func() bool {
		if lsSrv.Tick() < ticks && sentSrv <= lsSrv.Tick() {
			if err := lsSrv.SubmitInput(InputFrame{Tick: lsSrv.Tick(), Peer: srv.LocalID(), Bits: uint64(lsSrv.Tick()*3 + 1)}); err != nil {
				t.Fatalf("lsSrv.SubmitInput: %v", err)
			}
			sentSrv = lsSrv.Tick() + 1
		}
		if lsCli.Tick() < ticks && sentCli <= lsCli.Tick() {
			if err := lsCli.SubmitInput(InputFrame{Tick: lsCli.Tick(), Peer: cli.LocalID(), Bits: uint64(lsCli.Tick()*5 + 2)}); err != nil {
				t.Fatalf("lsCli.SubmitInput: %v", err)
			}
			sentCli = lsCli.Tick() + 1
		}
		for lsSrv.Tick() < ticks && lsSrv.Step() {
		}
		for lsCli.Tick() < ticks && lsCli.Step() {
		}
		return lsSrv.Tick() >= ticks && lsCli.Tick() >= ticks
	})

	if simSrv.tick != ticks || simCli.tick != ticks || simSrv.Checksum() != simCli.Checksum() {
		t.Fatalf("direct UDP lockstep states differ after %d ticks: srv=%+v cli=%+v", ticks, simSrv, simCli)
	}
	if d := append(lsSrv.Desyncs(), lsCli.Desyncs()...); len(d) != 0 {
		t.Fatalf("direct UDP lockstep desyncs: %+v", d)
	}
}

func TestRollbackDirectlyOnUDPServerAndClient(t *testing.T) {
	srv := listenUDPServer(t, Auth{})
	cli, err := DialUDP(srv.Addr().String(), srv.PublicKey(), []byte("tok"))
	if err != nil {
		t.Fatalf("DialUDP: %v", err)
	}
	defer func() { _ = cli.Close() }()

	simSrv := &udpRollbackSim{}
	simCli := &udpRollbackSim{}
	var desyncs []DesyncEvent
	rbSrv := NewRollbackSession(RollbackConfig{
		Transport:        srv,
		Sim:              simSrv,
		MaxRollback:      16,
		InputDelay:       1,
		ChecksumInterval: 8,
		OnDesync:         func(ev DesyncEvent) { desyncs = append(desyncs, ev) },
	})
	rbCli := NewRollbackSession(RollbackConfig{
		Transport:        cli,
		Sim:              simCli,
		MaxRollback:      16,
		InputDelay:       1,
		ChecksumInterval: 8,
		OnDesync:         func(ev DesyncEvent) { desyncs = append(desyncs, ev) },
	})

	const totalTicks = 40
	for tick := range uint32(totalTicks) {
		if err := rbSrv.Step(InputFrame{Bits: uint64(tick*3 + 1)}); err != nil {
			t.Fatalf("rbSrv.Step(%d): %v", tick, err)
		}
		if err := rbCli.Step(InputFrame{Bits: uint64(tick*7 + 2)}); err != nil {
			t.Fatalf("rbCli.Step(%d): %v", tick, err)
		}
		time.Sleep(2 * time.Millisecond)
	}

	awaitUDPCheck(t, 5*time.Second, "direct UDP rollback sessions to converge", func() bool {
		_ = rbSrv.Poll()
		_ = rbCli.Poll()
		return simSrv.tick == totalTicks && simCli.tick == totalTicks && simSrv.Checksum() == simCli.Checksum()
	})

	if len(desyncs) != 0 {
		t.Fatalf("direct UDP rollback desyncs: %+v", desyncs)
	}
}

func TestServerWorldLargeSnapshotsOverUDPBelowMTU(t *testing.T) {
	srv := listenUDPServer(t, Auth{})
	proxy := newUDPTestProxy(t, srv.Addr(), nil)
	cli, err := DialUDP(proxy.addr(), srv.PublicKey(), []byte("tok"))
	if err != nil {
		t.Fatalf("DialUDP: %v", err)
	}
	defer func() { _ = cli.Close() }()

	sw := NewServerWorld(srv)
	cw := NewClientWorld(cli, srv.LocalID())

	// Spawn enough entities with Props so the single full snapshot is > 3 KB (well above DefaultMTU = 1200).
	const entities = 60
	for i := range entities {
		sw.Spawn(EntityState{
			ComponentState: ComponentState{
				Kind:  uint16(i + 1),
				X:     float32(i) * 1.5,
				Y:     float32(i) * -2.25,
				Flags: uint32(i),
				Props: bytes.Repeat([]byte{byte(i + 1)}, 40),
			},
		})
	}

	if err := sw.Step(1); err != nil {
		t.Fatalf("ServerWorld.Step(1): %v", err)
	}

	awaitUDPCheck(t, 5*time.Second, "ClientWorld to receive fragmented snapshot over UDP", func() bool {
		cw.Poll()
		tick, ok := cw.LatestTick()
		return ok && tick == 1 && len(cw.Interpolate(1)) == entities
	})

	if maxDG := proxy.maxDatagramSize(); maxDG > DefaultMTU {
		t.Fatalf("wire datagram size %d exceeded DefaultMTU %d", maxDG, DefaultMTU)
	}
}

func TestUDPServerAndClientReliableLanesSequencedAndReconnect(t *testing.T) {
	chCfg := ChannelConfig{Lanes: 2, MTU: 400}
	srv := listenUDPServer(t, Auth{
		GracePeriod: 10 * time.Second,
		Channels:    chCfg,
	})
	cli, err := DialUDPWith(srv.Addr().String(), srv.PublicKey(), DialOptions{
		Token:    []byte("tok"),
		Channels: chCfg,
	})
	if err != nil {
		t.Fatalf("DialUDPWith: %v", err)
	}
	defer func() { _ = cli.Close() }()

	// Undeclared lane is rejected on both ends.
	if err := cli.Send(srv.LocalID(), ReliableLane(2), []byte("bad")); !errors.Is(err, ErrInvalidPacket) {
		t.Fatalf("cli.Send undeclared lane = %v, want ErrInvalidPacket", err)
	}
	if err := srv.Send(cli.LocalID(), ReliableLane(2), []byte("bad")); !errors.Is(err, ErrInvalidPacket) {
		t.Fatalf("srv.Send undeclared lane = %v, want ErrInvalidPacket", err)
	}

	// Send fragmented messages on ChannelReliableOrdered, ReliableLane(0), ReliableLane(1), and ChannelUnreliableSequenced.
	bigRel := bytes.Repeat([]byte("R"), 1500)
	bigLane0 := bytes.Repeat([]byte("L"), 1100)
	bigLane1 := bytes.Repeat([]byte("I"), 900)
	bigSeq := bytes.Repeat([]byte("S"), 1000)

	if err := cli.Send(srv.LocalID(), ChannelReliableOrdered, bigRel); err != nil {
		t.Fatalf("cli.Send reliable: %v", err)
	}
	if err := cli.Send(srv.LocalID(), ReliableLane(0), bigLane0); err != nil {
		t.Fatalf("cli.Send lane0: %v", err)
	}
	if err := cli.Send(srv.LocalID(), ReliableLane(1), bigLane1); err != nil {
		t.Fatalf("cli.Send lane1: %v", err)
	}
	if err := cli.Send(srv.LocalID(), ChannelUnreliableSequenced, bigSeq); err != nil {
		t.Fatalf("cli.Send sequenced: %v", err)
	}

	gotSrv := map[Channel][]byte{}
	awaitUDPCheck(t, 5*time.Second, "UDPServer to receive all 4 channels", func() bool {
		for {
			pkt, ok := srv.Recv()
			if !ok {
				break
			}
			gotSrv[pkt.Channel] = pkt.Payload
		}
		return len(gotSrv) == 4
	})
	if !bytes.Equal(gotSrv[ChannelReliableOrdered], bigRel) ||
		!bytes.Equal(gotSrv[ReliableLane(0)], bigLane0) ||
		!bytes.Equal(gotSrv[ReliableLane(1)], bigLane1) ||
		!bytes.Equal(gotSrv[ChannelUnreliableSequenced], bigSeq) {
		t.Fatal("received payload mismatch across channels")
	}

	// Reconnect within grace period: reliable streams continue without losing sequence alignment.
	oldID := cli.LocalID()
	if err := cli.Reconnect(); err != nil {
		t.Fatalf("cli.Reconnect: %v", err)
	}
	if !cli.Resumed() || cli.LocalID() != oldID {
		t.Fatalf("expected resumed session with ID %d, got resumed=%v id=%d", oldID, cli.Resumed(), cli.LocalID())
	}

	afterCli := []byte("after-reconnect-from-client")
	afterSrv := []byte("after-reconnect-from-server")
	if err := cli.Send(srv.LocalID(), ReliableLane(0), afterCli); err != nil {
		t.Fatalf("cli.Send after reconnect: %v", err)
	}
	if err := srv.Send(cli.LocalID(), ReliableLane(1), afterSrv); err != nil {
		t.Fatalf("srv.Send after reconnect: %v", err)
	}
	awaitUDPCheck(t, 5*time.Second, "post-reconnect reliable messages on both ends", func() bool {
		if pkt, ok := srv.Recv(); ok && pkt.Channel == ReliableLane(0) && bytes.Equal(pkt.Payload, afterCli) {
			afterCli = nil
		}
		if pkt, ok := cli.Recv(); ok && pkt.Channel == ReliableLane(1) && bytes.Equal(pkt.Payload, afterSrv) {
			afterSrv = nil
		}
		return afterCli == nil && afterSrv == nil
	})
}

func TestWebSocketAcceptsSequencedAndReliableLanes(t *testing.T) {
	chCfg := ChannelConfig{Lanes: 2}
	srv, err := ListenWebSocket("127.0.0.1:0", 1, Auth{Channels: chCfg})
	if err != nil {
		t.Fatalf("ListenWebSocket: %v", err)
	}
	defer func() { _ = srv.Close() }()

	cli, err := DialWebSocketWith("ws://"+srv.Addr().String()+"/", DialOptions{
		Token:    []byte("tok"),
		Channels: chCfg,
	})
	if err != nil {
		t.Fatalf("DialWebSocketWith: %v", err)
	}
	defer func() { _ = cli.Close() }()

	if err := cli.Send(srv.LocalID(), ReliableLane(2), []byte("nope")); !errors.Is(err, ErrInvalidPacket) {
		t.Fatalf("ws cli.Send undeclared lane = %v, want ErrInvalidPacket", err)
	}
	if err := srv.Send(cli.LocalID(), ReliableLane(2), []byte("nope")); !errors.Is(err, ErrInvalidPacket) {
		t.Fatalf("ws srv.Send undeclared lane = %v, want ErrInvalidPacket", err)
	}

	channels := []Channel{ChannelReliableOrdered, ChannelUnreliable, ChannelUnreliableSequenced, ReliableLane(0), ReliableLane(1)}
	for _, ch := range channels {
		if err := cli.Send(srv.LocalID(), ch, []byte("c:"+ch.String())); err != nil {
			t.Fatalf("ws cli.Send(%s): %v", ch, err)
		}
		if err := srv.Send(cli.LocalID(), ch, []byte("s:"+ch.String())); err != nil {
			t.Fatalf("ws srv.Send(%s): %v", ch, err)
		}
	}

	gotSrv := map[Channel]string{}
	gotCli := map[Channel]string{}
	awaitUDPCheck(t, 5*time.Second, "WebSocket to deliver all channels both ways", func() bool {
		for {
			pkt, ok := srv.Recv()
			if !ok {
				break
			}
			gotSrv[pkt.Channel] = string(pkt.Payload)
		}
		for {
			pkt, ok := cli.Recv()
			if !ok {
				break
			}
			gotCli[pkt.Channel] = string(pkt.Payload)
		}
		return len(gotSrv) == len(channels) && len(gotCli) == len(channels)
	})
	for _, ch := range channels {
		if gotSrv[ch] != "c:"+ch.String() {
			t.Fatalf("srv[%s] = %q, want %q", ch, gotSrv[ch], "c:"+ch.String())
		}
		if gotCli[ch] != "s:"+ch.String() {
			t.Fatalf("cli[%s] = %q, want %q", ch, gotCli[ch], "s:"+ch.String())
		}
	}
}

func TestUDPReliableResumeAfterGraceDropAndDialUDPResume(t *testing.T) {
	chCfg := ChannelConfig{Lanes: 1, MTU: 400}
	var clockMu sync.Mutex
	now := time.Unix(1_700_000_000, 0)
	clock := func() time.Time {
		clockMu.Lock()
		defer clockMu.Unlock()
		return now
	}
	advance := func(d time.Duration) {
		clockMu.Lock()
		now = now.Add(d)
		clockMu.Unlock()
	}

	srv := listenUDPServer(t, Auth{
		IdleTimeout: 3 * time.Second,
		GracePeriod: 30 * time.Second,
		Now:         clock,
		Channels:    chCfg,
	})
	cli, err := DialUDPWith(srv.Addr().String(), srv.PublicKey(), DialOptions{
		Token:    []byte("tok"),
		Channels: chCfg,
	})
	if err != nil {
		t.Fatalf("DialUDPWith: %v", err)
	}
	defer func() { _ = cli.Close() }()

	// Exchange reliable traffic so both sides advance relSeq > 1.
	for i := range 3 {
		if err := cli.Send(srv.LocalID(), ChannelReliableOrdered, []byte{byte('a' + i)}); err != nil {
			t.Fatal(err)
		}
		if err := srv.Send(cli.LocalID(), ReliableLane(0), []byte{byte('x' + i)}); err != nil {
			t.Fatal(err)
		}
	}
	gotSrv, gotCli := 0, 0
	awaitUDPCheck(t, 5*time.Second, "initial reliable exchange", func() bool {
		for _, ok := srv.Recv(); ok; _, ok = srv.Recv() {
			gotSrv++
		}
		for _, ok := cli.Recv(); ok; _, ok = cli.Recv() {
			gotCli++
		}
		return gotSrv == 3 && gotCli == 3
	})

	// 1. Trigger server IdleTimeout so session enters grace period (sess.link cleared -> PeerDropped), then cli.Reconnect() resumes it.
	// The client keeps sending pings and late acks on the wall clock, and the server stamps each one with the fake clock's current time, so a datagram read between advance and NextEvent makes the client fresh again. Advance until NextEvent sees the client silent for longer than IdleTimeout.
	awaitUDPCheck(t, 5*time.Second, "PeerDropped before Reconnect", func() bool {
		advance(5 * time.Second)
		sawDrop := false
		for ev, ok := srv.NextEvent(); ok; ev, ok = srv.NextEvent() {
			if ev.Kind == PeerDropped && ev.Peer == cli.LocalID() {
				sawDrop = true
			}
		}
		return sawDrop
	})

	oldID := cli.LocalID()
	if err := cli.Reconnect(); err != nil {
		t.Fatalf("Reconnect after grace drop: %v", err)
	}
	if !cli.Resumed() || cli.LocalID() != oldID {
		t.Fatalf("expected resumed peer %d, got resumed=%v id=%d", oldID, cli.Resumed(), cli.LocalID())
	}

	wantFromCli := []byte("after-grace-drop-client")
	wantFromSrv := []byte("after-grace-drop-server")
	if err := cli.Send(srv.LocalID(), ChannelReliableOrdered, wantFromCli); err != nil {
		t.Fatal(err)
	}
	if err := srv.Send(cli.LocalID(), ReliableLane(0), wantFromSrv); err != nil {
		t.Fatal(err)
	}
	awaitUDPCheck(t, 5*time.Second, "reliable delivery after grace-period drop + Reconnect", func() bool {
		if pkt, ok := srv.Recv(); ok && bytes.Equal(pkt.Payload, wantFromCli) {
			wantFromCli = nil
		}
		if pkt, ok := cli.Recv(); ok && bytes.Equal(pkt.Payload, wantFromSrv) {
			wantFromSrv = nil
		}
		return wantFromCli == nil && wantFromSrv == nil
	})

	// 2. Resume from a brand-new UDPClient instance via DialUDPWith{Resume: tok} while the server session is still active.
	tok := cli.ResumeToken()
	cli2, err := DialUDPWith(srv.Addr().String(), srv.PublicKey(), DialOptions{
		Token:    []byte("tok"),
		Resume:   tok,
		Channels: chCfg,
	})
	if err != nil {
		t.Fatalf("DialUDPWith resume: %v", err)
	}
	defer func() { _ = cli2.Close() }()
	if !cli2.Resumed() || cli2.LocalID() != oldID {
		t.Fatalf("DialUDPWith resume: got resumed=%v id=%d, want true/%d", cli2.Resumed(), cli2.LocalID(), oldID)
	}

	wantFromCli2 := []byte("after-dial-resume-client")
	wantFromSrv2 := []byte("after-dial-resume-server")
	if err := cli2.Send(srv.LocalID(), ChannelReliableOrdered, wantFromCli2); err != nil {
		t.Fatal(err)
	}
	if err := srv.Send(cli2.LocalID(), ReliableLane(0), wantFromSrv2); err != nil {
		t.Fatal(err)
	}
	awaitUDPCheck(t, 5*time.Second, "reliable delivery after DialUDPWith resume", func() bool {
		if pkt, ok := srv.Recv(); ok && bytes.Equal(pkt.Payload, wantFromCli2) {
			wantFromCli2 = nil
		}
		if pkt, ok := cli2.Recv(); ok && bytes.Equal(pkt.Payload, wantFromSrv2) {
			wantFromSrv2 = nil
		}
		return wantFromCli2 == nil && wantFromSrv2 == nil
	})
}
