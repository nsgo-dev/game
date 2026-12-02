package netplay

import (
	"slices"
	"testing"
)

type fakePeerListTransport struct {
	Transport
	peers []PeerID
}

func (f *fakePeerListTransport) Peers() []PeerID { return f.peers }

func TestInterestHistoryPruningAndPeerDisconnectCleanup(t *testing.T) {
	hub := NewLoopbackHub(LoopbackConfig{})
	srvBase := hub.AddPeer(1)
	cliAT := hub.AddPeer(2)
	cliBT := hub.AddPeer(3)
	tx := &fakePeerListTransport{Transport: srvBase, peers: []PeerID{2, 3}}

	srv := NewServerWorld(tx)
	cliA := NewClientWorld(cliAT, 1)
	cliB := NewClientWorld(cliBT, 1)

	grid := &GridInterest{
		CellSize: 100,
		Radius:   1,
		Focus: func(peer PeerID) (float32, float32, bool) {
			if peer == 2 {
				return 0, 0, true
			}
			return 500, 0, true
		},
	}
	srv.SetInterestProvider(grid)

	idA := srv.Spawn(EntityState{ComponentState: ComponentState{X: 10, Y: 10}})
	srv.Spawn(EntityState{ComponentState: ComponentState{X: 510, Y: 10}})

	// Step past historyCap (128) to verify bounded pruning of history, historyFiltered, and per-peer sentTicks.
	for tick := uint32(1); tick <= 300; tick++ {
		st, _ := srv.Entity(idA)
		st.X = float32(tick % 80)
		srv.Update(idA, st)
		if err := srv.Step(tick); err != nil {
			t.Fatalf("Step(%d): %v", tick, err)
		}
		cliA.Poll()
		cliB.Poll()

		if len(srv.history) > srv.historyCap {
			t.Fatalf("tick %d: len(history) = %d > %d", tick, len(srv.history), srv.historyCap)
		}
		if len(srv.historyFiltered) > srv.historyCap {
			t.Fatalf("tick %d: len(historyFiltered) = %d > %d", tick, len(srv.historyFiltered), srv.historyCap)
		}
		for p, ps := range srv.peers {
			if len(ps.sentTicks) > srv.historyCap {
				t.Fatalf("tick %d peer %d: len(sentTicks) = %d > %d", tick, p, len(ps.sentTicks), srv.historyCap)
			}
		}
	}

	// Disconnect peer 3: its peerReplState and sentTicks must be removed immediately.
	tx.peers = []PeerID{2}
	if err := srv.Step(301); err != nil {
		t.Fatalf("Step(301): %v", err)
	}
	if _, exists := srv.peers[3]; exists {
		t.Fatal("disconnected peer 3 still present in srv.peers")
	}
	if len(srv.peers) != 1 {
		t.Fatalf("len(srv.peers) = %d, want 1", len(srv.peers))
	}

	// SetEpoch clears historyFiltered and all per-peer sentTicks.
	srv.SetEpoch(srv.Epoch() + 1)
	if len(srv.historyFiltered) != 0 {
		t.Fatalf("len(historyFiltered) = %d after SetEpoch, want 0", len(srv.historyFiltered))
	}
	if ps := srv.peers[2]; ps == nil || len(ps.sentTicks) != 0 || ps.hasAck {
		t.Fatalf("peer 2 state not cleared after SetEpoch: %+v", ps)
	}
}

func TestInterestIgnoresAckForUnsentFilteredTick(t *testing.T) {
	hub := NewLoopbackHub(LoopbackConfig{})
	srvT := hub.AddPeer(1)
	cliT := hub.AddPeer(2)
	srv := NewServerWorld(srvT)
	cli := NewClientWorld(cliT, 1)

	srv.SetInterest(func(_ PeerID, _ EntityState) bool { return true })
	srv.SetPeerBudget(200, 60) // tight budget so tick 2 is deferred
	for i := range 20 {
		srv.Spawn(EntityState{ComponentState: ComponentState{Kind: 1, X: float32(i), Props: make([]byte, 40)}})
	}

	// Tick 1 sent (new peer starts with full bucket) and acked.
	if err := srv.Step(1); err != nil {
		t.Fatal(err)
	}
	cli.Poll()
	// Drain ack(1) and mutate every entity so tick 2 is deferred by budget.
	for _, e := range srv.Entities() {
		e.X += 10
		srv.Update(e.ID, e)
	}
	if err := srv.Step(2); err != nil {
		t.Fatal(err)
	}
	ps := srv.peers[2]
	if _, sent := ps.sentTicks[2]; sent {
		t.Fatal("expected tick 2 to be deferred and not recorded in sentTicks")
	}

	// Peer 2 spoofs an ack for tick 2 (which is in w.history[2] but was never sent to peer 2).
	if err := cliT.Send(1, ChannelUnreliable, encodeSnapshotAck(srv.Epoch(), 2)); err != nil {
		t.Fatal(err)
	}
	// Peer 2 also spoofs an ack for a future tick (9999) not in w.history.
	if err := cliT.Send(1, ChannelUnreliable, encodeSnapshotAck(srv.Epoch(), 9999)); err != nil {
		t.Fatal(err)
	}
	srv.drainAcks()
	if ps.ackedTick != 1 {
		t.Fatalf("ackedTick = %d after spoofed acks, want 1", ps.ackedTick)
	}
}

func TestInterestIgnoresAckForMaxSnapshotSizeSkippedAndPrunedTicks(t *testing.T) {
	hub := NewLoopbackHub(LoopbackConfig{})
	srvT := hub.AddPeer(1)
	cliT := hub.AddPeer(2)
	srv := NewServerWorld(srvT)
	cli := NewClientWorld(cliT, 1)

	srv.SetMaxSnapshotSize(256)
	srv.SetInterest(func(_ PeerID, _ EntityState) bool { return true })

	// Tick 1 succeeds with a small entity and peer 2 acks tick 1.
	srv.Spawn(EntityState{ComponentState: ComponentState{Kind: 1, X: 10}})
	if err := srv.Step(1); err != nil {
		t.Fatal(err)
	}
	cli.Poll()
	srv.drainAcks()
	ps := srv.peers[2]
	if !ps.hasAck || ps.ackedTick != 1 {
		t.Fatalf("ackedTick = %d (hasAck=%v), want 1", ps.ackedTick, ps.hasAck)
	}

	// Add an oversized entity so tick 2 fails encodeFullSubset with ErrPayloadTooLarge.
	hugeID := srv.Spawn(EntityState{ComponentState: ComponentState{Kind: 2, Props: make([]byte, 400)}})
	if err := srv.Step(2); err == nil {
		t.Fatal("expected ErrPayloadTooLarge on tick 2")
	}
	if _, sent := ps.sentTicks[2]; sent {
		t.Fatal("failed tick 2 should not be recorded in sentTicks")
	}
	if err := cliT.Send(1, ChannelUnreliable, encodeSnapshotAck(srv.Epoch(), 2)); err != nil {
		t.Fatal(err)
	}
	srv.drainAcks()
	if ps.ackedTick != 1 {
		t.Fatalf("ackedTick = %d after spoofed ack for ErrPayloadTooLarge tick 2, want 1", ps.ackedTick)
	}

	// Despawn the oversized entity and advance past historyCap so tick 1 is pruned, then spoof ack(1).
	srv.Despawn(hugeID)
	srv.SetInterest(nil)
	for tick := uint32(3); tick <= 140; tick++ {
		if err := srv.Step(tick); err != nil {
			t.Fatalf("Step(%d): %v", tick, err)
		}
	}
	if err := cliT.Send(1, ChannelUnreliable, encodeSnapshotAck(srv.Epoch(), 1)); err != nil {
		t.Fatal(err)
	}
	srv.drainAcks()
	if ps.hasAck {
		t.Fatalf("pruned filtered tick 1 ack should be ignored, got hasAck=%v ackedTick=%d", ps.hasAck, ps.ackedTick)
	}
}

type messyProvider struct {
	ids []EntityID
}

func (m *messyProvider) Prepare([]EntityState) {}
func (m *messyProvider) Query(_ PeerID, dst []EntityID) []EntityID {
	return append(dst, m.ids...)
}

func TestInterestSanitizesCustomProviderOutput(t *testing.T) {
	hub := NewLoopbackHub(LoopbackConfig{})
	srv := NewServerWorld(hub.AddPeer(1))
	cli := NewClientWorld(hub.AddPeer(2), 1)

	e1 := srv.Spawn(EntityState{ComponentState: ComponentState{Kind: 1, X: 10}})
	e2 := srv.Spawn(EntityState{ComponentState: ComponentState{Kind: 2, X: 20}})

	// Return unsorted, duplicated, and nonexistent IDs.
	srv.SetInterestProvider(&messyProvider{ids: []EntityID{999, e2, e1, e2, 0, e1}})
	if err := srv.Step(1); err != nil {
		t.Fatal(err)
	}
	if got := cli.Poll(); got != 1 {
		t.Fatalf("Poll = %d, want 1", got)
	}
	gotIDs := srv.peers[2].sentTicks[1]
	if !slices.Equal(gotIDs, []EntityID{e1, e2}) {
		t.Fatalf("sanitized sentTicks[1] = %v, want [%d %d]", gotIDs, e1, e2)
	}
	if _, ok := cli.Entity(999); ok {
		t.Fatal("nonexistent entity 999 leaked to client")
	}
}

func TestGridInterestPrepareQueryZeroAllocsSteadyState(t *testing.T) {
	grid := &GridInterest{
		CellSize: 100,
		Radius:   1,
		Focus: func(peer PeerID) (float32, float32, bool) {
			return float32(peer) * 50, float32(peer) * 50, true
		},
		Always: func(e EntityState) bool { return e.Kind == 99 },
	}
	ents := make([]EntityState, 500)
	for i := range ents {
		kind := uint16(1)
		if i == 0 {
			kind = 99
		}
		ents[i] = EntityState{
			ID: EntityID(i + 1),
			ComponentState: ComponentState{
				Kind: kind,
				X:    float32((i % 25) * 40),
				Y:    float32((i / 25) * 40),
			},
		}
	}
	buf := make([]EntityID, 0, 128)
	// Warm up backing buffers.
	grid.Prepare(ents)
	buf = grid.Query(2, buf[:0])

	allocs := testing.AllocsPerRun(50, func() {
		grid.Prepare(ents)
		for p := PeerID(2); p < 10; p++ {
			buf = grid.Query(p, buf[:0])
		}
	})
	if allocs != 0 {
		t.Fatalf("steady-state Prepare+Query allocated %.1f times/run, want 0", allocs)
	}
}
